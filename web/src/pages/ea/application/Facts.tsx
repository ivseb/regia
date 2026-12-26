// «Responsabili e importanza»: le persone, quanto conta, dove sta, a che cosa serve e che cosa ne facciamo. Ogni voce si
// cambia dove si legge. Chi ha solo continuity.write cambia i tempi di ripartenza e la funzione critica; il server
// verifica comunque. Le azioni della continuità arrivano qui con un'ancora (#modifica-rto, #modifica-rpo,
// #modifica-funzione-critica: continuityModel.ts) e aprono la voce giusta.
import { Suspense, lazy, useEffect, useRef, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter, useRouterState } from "@tanstack/react-router";
import { api, type ApplicationInput, type ElementDetail } from "../../../api";
import type { Profile } from "../../../api/eaApi";
import { Select } from "../../../components/select";
import { CRITICALITY, Criticality } from "../../../components/ui";
import { tr, type Key } from "../../../i18n/core";
import { useT } from "../../../i18n/react";
import { useCriticalityLabels } from "../../../lib/criticality";
import { useRegulations } from "../../../lib/regulations";
import { moduleOn } from "../../../modules";
import { useMe } from "../../../shell";
import { fmtMinutes } from "../../continuity/continuityModel";
import { PeopleRoles } from "../../elements/PeopleRoles";
import { DataKindsPicker, dataText, joinKinds } from "../ApplicationData";
import { DurationForm, FactForm, FactGroup, type Fact } from "./factParts";
import { Providers } from "./Providers";
import { usePurpose } from "./Purpose";

type App = NonNullable<ElementDetail["application"]>;

const AssignedTo = lazy(() => import("../../suppliers/AssignedTo").then((m) => ({ default: m.AssignedTo })));

// Valori suggeriti: sono dati salvati così come sono (la privacy e i filtri li leggono), non testi dell'interfaccia.
const HOSTING_EXAMPLES = ["on-premise", "cloud UE", "cloud extra UE", "SaaS"];

type Anchored = "criticality" | "rto" | "rpo" | "critical";
const ANCHORS: Record<string, Anchored | undefined> = {
  modifica: "criticality",
  "modifica-rto": "rto",
  "modifica-rpo": "rpo",
  "modifica-funzione-critica": "critical",
};

/** La voce aperta: una per volta, anche se la chiede l'indirizzo. L'ancora si consuma, così non si riapre da sola. */
function useOpenFact(canOpen: (id: string) => boolean) {
  const [open, setOpen] = useState("");
  const box = useRef<HTMLElement>(null);
  const hash = useRouterState({ select: (s) => s.location.hash });
  const router = useRouter();
  const asked = ANCHORS[hash ?? ""];
  const allowed = !!asked && canOpen(asked);
  useEffect(() => {
    if (!allowed) return;
    setOpen(asked);
    box.current?.querySelector(`[data-fact="${asked}"]`)?.scrollIntoView({ block: "start" });
    router.history.replace(window.location.pathname + window.location.search);
  }, [allowed, asked, router]);
  return { box, open, setOpen };
}

export function Facts({ detail, profile }: { detail: ElementDetail; profile: Profile | undefined }) {
  const t = useT();
  const me = useMe().data;
  const perms = me?.active_tenant?.permissions ?? [];
  const has = (p: string) => perms.includes("*") || perms.includes(p);
  const on = moduleOn(me, "architecture");
  const full = on && has("architecture.write");
  const continuity = full || (on && has("continuity.write"));
  const app = detail.application!;
  const { box, open, setOpen } = useOpenFact((id) => (id === "criticality" ? full : continuity));
  const importance = useImportance(app, full, continuity);
  const place = usePlace(app, profile, full);
  const purpose = usePurpose(app, profile, full);
  // Un salvataggio lento chiude la sua voce, non quella che nel frattempo si è aperta.
  const group = { open, onOpen: setOpen, onClose: (id: string) => setOpen((now) => (now === id ? "" : now)) };
  return (
    <section
      ref={box}
      className="flex min-w-0 flex-col gap-4"
      aria-label={t("ea.application.facts.title")}
      data-testid="application-facts"
    >
      <h2 className="m-0 text-[17px] font-bold">{t("ea.application.facts.title")}</h2>
      <div className="grid grid-cols-1 gap-x-8 gap-y-6 xl:grid-cols-2">
        <FactGroup title={t("ea.application.facts.people")} facts={[]} {...group}>
          <PeopleRoles detail={detail} />
          <Suspense fallback={null}>
            <AssignedTo appKey={detail.element.key || detail.element.id} />
          </Suspense>
        </FactGroup>
        <FactGroup title={t("ea.application.facts.weight")} facts={importance} {...group} />
        <FactGroup title={t("ea.application.facts.place")} facts={place} {...group} />
        <FactGroup title={t("ea.application.facts.purpose")} facts={purpose} {...group} />
      </div>
      {moduleOn(me, "grc") && <Providers app={app} />}
    </section>
  );
}

/** Salva un cambiamento e rilegge ciò che lo mostra: scheda, elenchi, mappa, continuità e storia. */
function useSave(app: App) {
  const qc = useQueryClient();
  return async (change: ApplicationInput) => {
    await api.updateApplication(app.id, change);
    for (const key of ["element", "applications", "ea", "continuity", "activity"])
      void qc.invalidateQueries({ queryKey: [key] });
  };
}

/** Un valore scelto da un elenco breve. */
function Choice({ label, value, options, onChange }: ChoiceProps) {
  return (
    <Select className="field max-w-xs" aria-label={label} value={value} onChange={(e) => onChange(e.target.value)}>
      {options.map(([k, name]) => (
        <option key={k} value={k}>
          {name}
        </option>
      ))}
    </Select>
  );
}
type ChoiceProps = { label: string; value: string; options: [string, string][]; onChange: (v: string) => void };

function useImportance(app: App, full: boolean, continuity: boolean): Fact[] {
  const t = useT();
  const save = useSave(app);
  const norms = useRegulations();
  useCriticalityLabels();
  const critical = t(norms.dora ? "ea.application.critical.dora" : "ea.application.critical");
  const kinds = app.data_guided === false ? joinKinds(app.data_kinds ?? []) : (app.data_classification ?? "");
  const duration = (id: "rto" | "rpo", minutes: number | null): Fact => ({
    id,
    label: t(`application.${id}`),
    value: minutes === null ? null : fmtMinutes(minutes),
    editor: continuity
      ? (close) => (
          <DurationForm
            label={t(`application.${id}`)}
            minutes={minutes}
            hint={t(`application.${id}Hint`)}
            onSave={(m) => save(m === null ? { clear: [`${id}_minutes`] } : { [`${id}_minutes`]: m })}
            onClose={close}
          />
        )
      : undefined,
  });
  return [
    {
      id: "criticality",
      label: t("work.elementsections.criticality"),
      value: app.criticality ? <Criticality value={app.criticality} /> : null,
      editor: full
        ? (close) => (
            <FactForm
              label={t("work.elementsections.criticality")}
              initial={app.criticality ?? ""}
              onSave={(v) => save(v ? { criticality: v } : { clear: ["criticality"] })}
              onClose={close}
            >
              {(v, set) => (
                <Choice
                  label={t("work.elementsections.criticality")}
                  value={v}
                  options={[["", t("ea.application.unknown")], ...Object.entries(CRITICALITY)]}
                  onChange={set}
                />
              )}
            </FactForm>
          )
        : undefined,
    },
    {
      id: "critical",
      label: critical,
      value: t(app.supports_critical_function ? "ea.application.yes" : "ea.application.no"),
      editor: continuity
        ? (close) => (
            <FactForm
              label={critical}
              initial={app.supports_critical_function}
              onSave={(v) => save({ supports_critical_function: v })}
              onClose={close}
            >
              {(v, set) => (
                <Choice
                  label={critical}
                  value={v ? "yes" : "no"}
                  options={(["yes", "no"] as const).map((k) => [k, t(`ea.application.${k}`)])}
                  onChange={(k) => set(k === "yes")}
                />
              )}
            </FactForm>
          )
        : undefined,
    },
    duration("rto", app.rto_minutes),
    duration("rpo", app.rpo_minutes),
    {
      id: "data",
      label: t("ea.application.data"),
      value: app.data_classification ? dataText(app) : null,
      editor: full
        ? (close) => (
            <FactForm
              label={t("ea.application.data")}
              initial={kinds}
              onSave={(v) => save(v ? { data_classification: v } : { clear: ["data_classification"] })}
              onClose={close}
            >
              {(v, set) => <DataKindsPicker value={v} onChange={set} />}
            </FactForm>
          )
        : undefined,
    },
  ];
}

function usePlace(app: App, profile: Profile | undefined, full: boolean): Fact[] {
  const t = useT();
  const save = useSave(app);
  const text = (id: "hosting" | "code", label: string, hint: string, value: ReactNode): Fact => ({
    id,
    label,
    value: app[id] ? value : null,
    editor: full
      ? (close) => (
          <FactForm
            label={label}
            initial={app[id] ?? ""}
            hint={hint}
            onSave={(v) => save({ [id]: v.trim() })}
            onClose={close}
          >
            {(v, set) => (
              <>
                <input
                  className="field max-w-xs"
                  aria-label={label}
                  maxLength={60}
                  value={v}
                  list={id === "hosting" ? "hosting-examples" : undefined}
                  onChange={(e) => set(e.target.value)}
                />
                {id === "hosting" && (
                  <datalist id="hosting-examples">
                    {HOSTING_EXAMPLES.map((h) => (
                      <option key={h} value={h} />
                    ))}
                  </datalist>
                )}
              </>
            )}
          </FactForm>
        )
      : undefined,
  });
  const origins = (["internal", "third_party"] as const).map((k): [string, string] => [
    k,
    t(`application.origin.${k}`),
  ]);
  return [
    // Chi la raggiunge lo dicono le pipeline a ogni rilascio: qui si legge e basta.
    ...(profile?.exposure
      ? [
          {
            id: "exposure",
            label: t("ea.landscape.reached"),
            value: tr(`ea.landscape.exposure.${profile.exposure}` as Key),
          },
        ]
      : []),
    text("hosting", t("ea.application.hosting"), t("application.hostingHint"), app.hosting),
    {
      id: "origin",
      label: t("application.origin"),
      value: t(`application.origin.${app.origin ?? "internal"}`),
      editor: full
        ? (close) => (
            <FactForm
              label={t("application.origin")}
              initial={app.origin ?? "internal"}
              hint={t("application.originHint")}
              onSave={(v) => save({ origin: v })}
              onClose={close}
            >
              {(v, set) => (
                <Choice
                  label={t("application.origin")}
                  value={v}
                  options={origins}
                  onChange={(k) => set(k as typeof v)}
                />
              )}
            </FactForm>
          )
        : undefined,
    },
    text(
      "code",
      t("work.elementsections.code"),
      t("application.codeHint"),
      <span className="font-mono text-[13px]">{app.code}</span>,
    ),
  ];
}

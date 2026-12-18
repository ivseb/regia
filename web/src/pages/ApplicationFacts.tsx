// Blocco «Applicazione» della scheda di un'applicazione (verifica di usabilità, seconda ondata 2A):
// - B2: «Modifica» apre il modulo per codice, team owner, criticità, funzione critica, dati, hosting,
//   RTO e RPO (PATCH /architecture/applications/{id}). Chi ha solo continuity.write cambia RTO, RPO e
//   funzione critica; le azioni del cruscotto della continuità aprono il modulo sul campo giusto
//   con l'ancora #modifica-rto, #modifica-rpo o #modifica-funzione-critica (continuityModel.ts).
// - G32: «Dati» è una scelta guidata (DatiApplicazione.tsx).
// - F19: i fornitori ICT da cui dipende l'applicazione, collegabili da qui.
// - Fornitori delegati: «Affidata a Nordsoft fino al 30/06/2027» (fornitori/AffidataA.tsx).
import { useNorme } from "../norme";
import { Suspense, lazy, useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useRouter, useRouterState } from "@tanstack/react-router";
import { api, type ApplicationInput, type ElementDetail } from "../api";
import { useMe } from "../shell";
import { moduleOn } from "../modules";
import { CRITICALITY, Criticality, ErrorNote, SectionTitle } from "../ui";
import { useCriticalityLabels } from "../criticita";
import { EntitySelect, Select } from "../select";
import { useT } from "../i18n/react";
import { fmtMinutes, splitMinutes, toMinutes, type DurationUnit } from "../continuityModel";
import { riskApi } from "../riskApi";
import { RefList } from "./riskUi";
import { DataKindsPicker, dataText, joinKinds } from "./DatiApplicazione";

type App = NonNullable<ElementDetail["application"]>;

const AffidataA = lazy(() => import("./fornitori/AffidataA").then((m) => ({ default: m.AffidataA })));
const ContinuityBlock = lazy(() =>
  import("./continuita/ContinuityBlock").then((m) => ({ default: m.ContinuityBlock })),
);

// Valori suggeriti per l'hosting: sono dati salvati così come sono (la privacy e i filtri li leggono),
// non testi dell'interfaccia, quindi non passano dal catalogo delle traduzioni.
const HOSTING_ESEMPI = ["on-premise", "cloud UE", "cloud extra UE", "SaaS"];

/** Ancore che aprono il modulo; il campo da mettere a fuoco. */
const ANCHOR = /^modifica(?:-(rto|rpo|funzione-critica))?$/;
const FOCUS: Record<string, string> = { rto: "app-rto", rpo: "app-rpo", "funzione-critica": "app-critica" };

export function ApplicationFacts({ app }: { app: App }) {
  const t = useT();
  const me = useMe().data;
  const perms = me?.active_tenant?.permissions ?? [];
  const has = (p: string) => perms.includes("*") || perms.includes(p);
  // Il server verifica comunque: qui si offre solo ciò che sarà accettato.
  const full = has("architecture.write") && moduleOn(me, "architecture");
  const canEdit = full || (has("continuity.write") && moduleOn(me, "architecture"));
  const [editing, setEditing] = useState(false);
  const [saved, setSaved] = useState(false);
  const [focus, setFocus] = useState("");
  const ref = useRef<HTMLElement>(null);
  const hash = useRouterState({ select: (s) => s.location.hash });
  const router = useRouter();
  useEffect(() => {
    const m = ANCHOR.exec(hash ?? "");
    if (!m || !canEdit) return;
    setEditing(true);
    setSaved(false);
    setFocus(FOCUS[m[1] ?? ""] ?? "");
    ref.current?.scrollIntoView({ block: "start" });
    // L'ancora si consuma: tornando alla scheda il modulo non si riapre da solo.
    router.history.replace(window.location.pathname + window.location.search);
  }, [hash, canEdit, router]);
  const rows: [string, React.ReactNode][] = [
    [t("lavoro.elementsections.code"), app.code ?? "—"],
    [t("lavoro.elementsections.teamOwner"), app.team ?? "—"],
    [t("applicazione.origin"), t(`applicazione.origin.${app.origin ?? "internal"}`)],
    [
      t("lavoro.elementsections.criticality"),
      <Criticality value={app.criticality} critical={app.supports_critical_function} />,
    ],
    [t("lavoro.elementsections.data"), dataText(app)],
    [t("applicazione.hosting"), app.hosting ?? "—"],
    [
      t("applicazione.rtoRpo"),
      app.rto_minutes != null || app.rpo_minutes != null
        ? `${fmtMinutes(app.rto_minutes)} / ${fmtMinutes(app.rpo_minutes)}`
        : "—",
    ],
    [t("lavoro.elementsections.logicalAssets"), app.assets.join(", ") || "—"],
  ];
  return (
    <>
      <section
        ref={ref}
        className="flex scroll-mt-4 flex-col gap-2"
        aria-label={t("lavoro.elementsections.application")}
      >
        <SectionTitle
          aside={
            canEdit &&
            !editing && (
              <button
                type="button"
                className="text-[12px] text-accent underline"
                onClick={() => (setEditing(true), setSaved(false), setFocus(""))}
              >
                {t("applicazione.edit")}
              </button>
            )
          }
        >
          {t("lavoro.elementsections.application")}
        </SectionTitle>
        {moduleOn(me, "devsecops") && has("element.read") && !editing && (
          <Link className="self-start" to="/configurazione/collegamenti" search={{ app: app.id } as never}>
            {t("adozione.titleGuide")}
          </Link>
        )}
        {!editing && (
          <dl className="m-0 grid grid-cols-[120px_minmax(0,1fr)]">
            {rows.map(([k, v]) => (
              <div key={k} className="contents">
                <dt className="border-b border-hair py-1.5 text-muted">{k}</dt>
                <dd className="m-0 border-b border-hair py-1.5">{v}</dd>
              </div>
            ))}
          </dl>
        )}
        {!editing && app.key && (
          <Suspense fallback={null}>
            <AffidataA appKey={app.key} />
          </Suspense>
        )}
        {saved && !editing && (
          <p role="status" className="m-0 text-[12.5px] text-muted">
            {t("applicazione.saved")}
          </p>
        )}
        {editing && (
          <EditApplication app={app} full={full} focus={focus} onClose={(ok) => (setEditing(false), setSaved(ok))} />
        )}
      </section>
      {moduleOn(me, "grc") && <ApplicationProviders app={app} />}
      {/* «Continuità» subito sotto i dati dell'applicazione (seconda verifica per compiti, ondata B):
          capability servite con la loro BIA, «Apri» e «Avvia la BIA». Prima stava in fondo alla
          sezione dell'architettura. Con il modulo spento non compare. */}
      {moduleOn(me, "continuity") && (
        <Suspense fallback={null}>
          <ContinuityBlock kind="application" refKey={app.key || app.id} />
        </Suspense>
      )}
    </>
  );
}

function EditApplication({
  app,
  full,
  focus,
  onClose,
}: {
  app: App;
  full: boolean;
  focus: string;
  onClose: (saved: boolean) => void;
}) {
  const t = useT();
  useCriticalityLabels();
  const norme = useNorme();
  const qc = useQueryClient();
  const rto0 = splitMinutes(app.rto_minutes);
  const rpo0 = splitMinutes(app.rpo_minutes);
  const data0 = app.data_guided === false ? joinKinds(app.data_kinds ?? []) : (app.data_classification ?? "");
  const [f, setF] = useState({
    code: app.code ?? "",
    origin: app.origin ?? "internal",
    team: app.team_id ?? "",
    crit: app.criticality ?? "",
    critical: app.supports_critical_function,
    data: data0,
    hosting: app.hosting ?? "",
    rto: rto0.value,
    rtoUnit: rto0.unit,
    rpo: rpo0.value,
    rpoUnit: rpo0.unit,
  });
  const formRef = useRef<HTMLFormElement>(null);
  useEffect(() => {
    const el =
      (focus && document.getElementById(focus)) ||
      formRef.current?.querySelector<HTMLElement>("input:not([disabled]), select:not([disabled])");
    el?.focus();
  }, [focus]);
  const bad = (v: string) => v.trim() !== "" && toMinutes(v, "min") == null;
  const save = useMutation({
    mutationFn: () => {
      const p: ApplicationInput = {};
      const clear: NonNullable<ApplicationInput["clear"]> = [];
      if (full) {
        if (f.code.trim() !== (app.code ?? "")) p.code = f.code.trim();
        if (f.team !== (app.team_id ?? "")) p.team_id = f.team;
        if (f.origin !== (app.origin ?? "internal")) p.origin = f.origin as "internal" | "third_party";
        if (f.crit !== (app.criticality ?? "")) p.criticality = f.crit;
        if (f.data !== data0 || app.data_guided === false) {
          if (f.data) p.data_classification = f.data;
          else if (app.data_classification) clear.push("data_classification");
        }
        if (f.hosting.trim() !== (app.hosting ?? "")) p.hosting = f.hosting.trim();
      }
      if (f.critical !== app.supports_critical_function) p.supports_critical_function = f.critical;
      const rto = toMinutes(f.rto, f.rtoUnit);
      if (rto !== app.rto_minutes) {
        if (rto != null) p.rto_minutes = rto;
        else clear.push("rto_minutes");
      }
      const rpo = toMinutes(f.rpo, f.rpoUnit);
      if (rpo !== app.rpo_minutes) {
        if (rpo != null) p.rpo_minutes = rpo;
        else clear.push("rpo_minutes");
      }
      if (clear.length) p.clear = clear;
      return api.updateApplication(app.id, p);
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["element"] });
      qc.invalidateQueries({ queryKey: ["applications"] });
      qc.invalidateQueries({ queryKey: ["continuity"] });
      qc.invalidateQueries({ queryKey: ["activity"] });
      onClose(true);
    },
  });
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  const duration = (k: "rto" | "rpo") => {
    const unitKey = k === "rto" ? "rtoUnit" : "rpoUnit";
    return (
      <div className="flex flex-col gap-1">
        <label htmlFor={`app-${k}`} className="label">
          {t(`applicazione.${k}`)}
        </label>
        <div className="flex gap-2">
          <input
            id={`app-${k}`}
            className="field w-24 tabular"
            inputMode="decimal"
            value={f[k]}
            onChange={set(k)}
            aria-invalid={bad(f[k]) || undefined}
            aria-describedby={`app-${k}-hint`}
          />
          <Select
            className="field w-28"
            aria-label={t(`applicazione.${k}`)}
            value={f[unitKey]}
            onChange={(e) => setF({ ...f, [unitKey]: e.target.value as DurationUnit })}
          >
            {(["min", "h", "d"] as const).map((u) => (
              <option key={u} value={u}>
                {t(`applicazione.unit.${u}`)}
              </option>
            ))}
          </Select>
        </div>
        <p id={`app-${k}-hint`} className="m-0 text-[12px] text-muted">
          {bad(f[k]) ? t("applicazione.badDuration") : t(`applicazione.${k}Hint`)}
        </p>
      </div>
    );
  };
  return (
    <form
      ref={formRef}
      className="grid grid-cols-1 gap-3 sm:grid-cols-2"
      aria-label={t("applicazione.editTitle")}
      data-testid="modifica-applicazione"
      onSubmit={(e) => {
        e.preventDefault();
        if (!bad(f.rto) && !bad(f.rpo)) save.mutate();
      }}
    >
      {!full && (
        <p className="m-0 border-l-[3px] border-accent pl-3 text-[13px] sm:col-span-2">
          {t("applicazione.continuityOnly")}
        </p>
      )}
      <label className="flex flex-col gap-1">
        <span className="label">{t("lavoro.elementsections.code")}</span>
        <input
          className="field font-mono"
          value={f.code}
          onChange={set("code")}
          disabled={!full}
          maxLength={60}
          aria-describedby="app-code-hint"
        />
        <span id="app-code-hint" className="text-[12px] text-muted">
          {t("applicazione.codeHint")}
        </span>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("lavoro.elementsections.teamOwner")}</span>
        <EntitySelect
          kind="team"
          noneLabel="—"
          className="field"
          value={f.team}
          onChange={(v) => setF({ ...f, team: v })}
          disabled={!full}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("applicazione.origin")}</span>
        <Select
          className="field"
          value={f.origin}
          onChange={set("origin")}
          disabled={!full}
          aria-describedby="app-origin-hint"
        >
          <option value="internal">{t("applicazione.origin.internal")}</option>
          <option value="third_party">{t("applicazione.origin.third_party")}</option>
        </Select>
        <span id="app-origin-hint" className="text-[12px] text-muted">
          {t("applicazione.originHint")}
        </span>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("lavoro.elementsections.criticality")}</span>
        <Select className="field" value={f.crit} onChange={set("crit")} disabled={!full}>
          <option value="">—</option>
          {Object.entries(CRITICALITY).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </Select>
      </label>
      <label className="flex items-center gap-2 self-end pb-2">
        <input
          id="app-critica"
          type="checkbox"
          checked={f.critical}
          onChange={(e) => setF({ ...f, critical: e.target.checked })}
        />
        <span>{norme.dora ? t("applicazione.critical") : t("shell.ritocchi.funzioneCritica")}</span>
      </label>
      <div className="sm:col-span-2">
        <DataKindsPicker value={f.data} onChange={(v) => setF({ ...f, data: v })} disabled={!full} />
      </div>
      <label className="flex flex-col gap-1 sm:col-span-2">
        <span className="label">{t("applicazione.hosting")}</span>
        <input
          className="field"
          value={f.hosting}
          onChange={set("hosting")}
          disabled={!full}
          maxLength={60}
          list="app-hosting-esempi"
          aria-describedby="app-hosting-hint"
        />
        <datalist id="app-hosting-esempi">
          {HOSTING_ESEMPI.map((h) => (
            <option key={h} value={h} />
          ))}
        </datalist>
        <span id="app-hosting-hint" className="text-[12px] text-muted">
          {t("applicazione.hostingHint")}
        </span>
      </label>
      {duration("rto")}
      {duration("rpo")}
      <p className="m-0 text-[12px] text-muted sm:col-span-2">{t("applicazione.durationEmpty")}</p>
      <div className="flex gap-2 sm:col-span-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {t("applicazione.save")}
        </button>
        <button type="button" className="btn" onClick={() => onClose(false)}>
          {t("applicazione.cancel")}
        </button>
      </div>
      <div className="sm:col-span-2">
        <ErrorNote error={save.error} />
      </div>
    </form>
  );
}

/** I fornitori ICT da cui dipende l'applicazione (F19): si collegano e scollegano da qui. */
function ApplicationProviders({ app }: { app: App }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["app-providers", app.id],
    queryFn: () => riskApi.applicationProviders(app.id),
    retry: false,
  });
  const [pick, setPick] = useState("");
  const done = () => {
    setPick("");
    qc.invalidateQueries({ queryKey: ["app-providers", app.id] });
    qc.invalidateQueries({ queryKey: ["element"] });
  };
  const link = useMutation({ mutationFn: () => riskApi.linkApp(pick, app.id), onSuccess: done });
  const unlink = useMutation({
    mutationFn: (provider: string) => riskApi.unlinkApp(provider, app.id),
    onSuccess: done,
  });
  if (!q.data) return null; // senza permessi o con il modulo spento il blocco non c'è
  const linked = new Set(q.data.providers.map((p) => p.id));
  return (
    <section
      className="flex flex-col gap-2"
      aria-label={t("applicazione.providers.title")}
      data-testid="fornitori-applicazione"
    >
      <SectionTitle>{t("applicazione.providers.title")}</SectionTitle>
      <RefList
        items={q.data.providers}
        empty={t("applicazione.providers.empty")}
        onRemove={q.data.can_edit ? (r) => unlink.mutate(r.id) : undefined}
        busy={unlink.isPending}
      />
      {q.data.can_edit ? (
        <>
          <form
            className="flex flex-wrap gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              if (pick) link.mutate();
            }}
          >
            <EntitySelect
              kind="supplier"
              className="field max-w-sm"
              aria-label={t("applicazione.providers.pick")}
              required
              noneLabel={t("applicazione.providers.pick")}
              filter={(o) => !linked.has(o.value)}
              value={pick}
              onChange={setPick}
            />
            <button className="btn" disabled={link.isPending || !pick}>
              {t("applicazione.providers.link")}
            </button>
          </form>
          <Link to="/rischi" search={{ tab: "fornitori" }} className="text-[12.5px] text-accent underline">
            {t("applicazione.providers.new")}
          </Link>
        </>
      ) : (
        <p className="m-0 text-[12.5px] text-muted">{t("applicazione.providers.readOnly")}</p>
      )}
      <ErrorNote error={link.error ?? unlink.error} />
    </section>
  );
}

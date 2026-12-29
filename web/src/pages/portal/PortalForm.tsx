// Il modulo di una voce del catalogo del portale: i passi con i loro campi, le stesse parti per il wizard del
// richiedente (Portal.tsx) e per l'anteprima dal vivo dell'editor (PortalCatalogConfig.tsx).
import { useDrivers, type Drivers } from "../../components/drivers";
import { Select } from "../../components/select";
import { useEffect, useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { reportApi } from "../../api/reportApi";
import { CustomFieldsForm, formFacts, isEmpty, visibleIn } from "../../components/fields";
import { compiled, evalCondition, type Facts } from "../../lib/condition";
import type { EntryView, NamedKey, StepField, StepView } from "../../api/portalCatalogApi";
import type { PortalDraft } from "../../api/reportApi";
import { date } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { Markdown } from "../../components/markdown";
import { useStateName } from "../../lib/stateLabels";
import type { PortalDraftFile } from "../../api/reportApi";

/** Fasi che per chi chiede hanno un nome da persona, non da processo («Triage» → «Prima lettura»). */
const PORTAL_PHASE: Record<string, Key> = {
  Triage: "portal.fase.triage",
  Prioritizzazione: "portal.fase.prioritizzazione",
};

/** Il nome di una fase come lo legge il richiedente: l'etichetta del portale se c'è, altrimenti quella della lingua. */
export function usePortalPhase(): (name: string) => string {
  const t = useT();
  const stateName = useStateName();
  return (name) => (PORTAL_PHASE[name] ? t(PORTAL_PHASE[name]) : stateName(name));
}

export type Form = {
  title: string;
  description: string;
  requesting_unit_id: string;
  driver: string;
  is_mandatory: boolean;
  regulatory_deadline: string;
  desired_date: string;
  /** Sponsor scelto dal richiedente (voce con lo sponsor indicato dal richiedente) e il suo nome. */
  sponsor_id: string;
  sponsor_name: string;
};

export const EMPTY: Form = {
  title: "",
  description: "",
  requesting_unit_id: "",
  driver: "",
  is_mandatory: false,
  regulatory_deadline: "",
  desired_date: "",
  sponsor_id: "",
  sponsor_name: "",
};

/**
 * La voce come la vede il richiedente: senza i campi obbligatori solo da una fase interna (es. «Piano di rilascio ·
 * obbligatorio da Pianificazione»), che li compila chi lavora la richiesta. Un campo che il modulo chiede come
 * obbligatorio resta. Un passo che resta senza campi non compare.
 */
export function portalEntry(entry: EntryView): EntryView {
  const internal = new Set(entry.fields.filter((f) => !f.required && !!f.required_from).map((f) => f.key));
  if (internal.size === 0) return entry;
  const steps = entry.steps
    .map((s) => ({ ...s, fields: s.fields.filter((x) => x.std || !internal.has(x.key)) }))
    .filter((s, i) => s.fields.length > 0 || entry.steps[i].fields.length === 0);
  return { ...entry, steps, fields: entry.fields.filter((f) => !internal.has(f.key)) };
}

export function formOf(d?: Pick<PortalDraft, "title" | "data">): { f: Form; custom: Record<string, unknown> } {
  if (!d) return { f: EMPTY, custom: {} };
  const s = (k: string) => (typeof d.data[k] === "string" ? (d.data[k] as string) : "");
  return {
    f: {
      ...EMPTY,
      title: d.title,
      description: s("description"),
      requesting_unit_id: s("requesting_unit_id"),
      driver: s("driver"),
      is_mandatory: d.data.is_mandatory === true,
      regulatory_deadline: s("regulatory_deadline"),
      desired_date: s("desired_date"),
      sponsor_id: s("sponsor_id"),
      sponsor_name: s("sponsor_name"),
    },
    custom: (d.data.fields as Record<string, unknown>) ?? {},
  };
}

export function Field({
  label,
  hint,
  required,
  children,
}: {
  label: string;
  hint?: string;
  required?: boolean;
  children: ReactNode;
}) {
  return (
    <label className="flex flex-col gap-1.5">
      <span className="label">
        {label}
        {required && <span className="text-flag"> *</span>}
      </span>
      {children}
      {hint && <span className="text-[12.5px] text-muted">{hint}</span>}
    </label>
  );
}

/** I fatti per le condizioni di visibilità: i valori dei campi più quelli della domanda. */
export function entryFacts(entry: EntryView, f: Form, custom: Record<string, unknown>, drivers: Drivers): Facts {
  return formFacts(entry.fields, custom, {
    tipo: [entry.type],
    // La chiave e la parola italiana che il costruttore delle condizioni suggerisce («normativo»), come sul server.
    ...(f.driver ? { driver: drivers.words(f.driver) } : {}),
    obbligatoria: [f.is_mandatory],
  });
}

const stdVisible = (s: StepField, facts: Facts) => !s.visible_when || evalCondition(compiled(s.visible_when), facts);
// La scadenza normativa compare solo con l'obbligo spuntato: nascosta, non si chiede.
const stdShown = (s: StepField, f: Form, facts: Facts) =>
  stdVisible(s, facts) && (s.key !== "regulatory_deadline" || f.is_mandatory);

/** Titolo di un passo: quello scelto, altrimenti il nome di prodotto del modello o «Passo N». */
export function useStepTitle() {
  const t = useT();
  return (s: { title?: string; preset?: string }, index: number) =>
    s.title ||
    (s.preset === "context"
      ? t("work.portal.stepContext")
      : s.preset === "details"
        ? t("work.portal.stepDetails")
        : t("work.catalogo.stepN", { n: index + 1 }));
}

/** Mancano campi obbligatori visibili in questo passo? */
export function stepIncomplete(
  entry: EntryView,
  step: StepView,
  f: Form,
  custom: Record<string, unknown>,
  facts: Facts,
): boolean {
  return step.fields.some((sf) => {
    if (!sf.required || !stdShown(sf, f, facts)) return false;
    if (sf.std) {
      const v = (f as unknown as Record<string, unknown>)[sf.key];
      return typeof v === "boolean" ? !v : isEmpty(v);
    }
    const fv = entry.fields.find((x) => x.key === sf.key);
    return !!fv && visibleIn(fv, facts) && isEmpty(custom[sf.key]);
  });
}

/** Le etichette dei campi obbligatori visibili ancora vuoti nel passo: si scrivono sotto «Avanti» spento, non solo come asterischi. */
export function useMissingInStep() {
  const t = useT();
  const std: Record<string, string> = {
    requesting_unit_id: t("work.portal.unitLabel"),
    driver: t("work.portal.whyLabel"),
    desired_date: t("work.portal.whenLabel"),
    is_mandatory: t("work.portal.mandatory"),
    regulatory_deadline: t("work.portal.deadlineLabel"),
  };
  return (entry: EntryView, step: StepView, f: Form, custom: Record<string, unknown>, facts: Facts): string[] =>
    step.fields.flatMap((sf) => {
      if (!sf.required || !stdShown(sf, f, facts)) return [];
      if (sf.std) {
        const v = (f as unknown as Record<string, unknown>)[sf.key];
        const empty = typeof v === "boolean" ? !v : isEmpty(v);
        return empty ? [sf.label || std[sf.key] || sf.key] : [];
      }
      const fv = entry.fields.find((x) => x.key === sf.key);
      return fv && visibleIn(fv, facts) && isEmpty(custom[sf.key]) ? [sf.label || fv.name] : [];
    });
}

/** Il primo passo: che cosa serve, sempre presente. */
export function FirstStep({
  entry,
  f,
  set,
  extra,
}: {
  entry: EntryView;
  f: Form;
  set: (k: keyof Form) => (e: { target: { value: string } }) => void;
  extra?: ReactNode;
}) {
  const t = useT();
  return (
    <>
      {entry.intro && (
        <div className="max-w-2xl text-muted">
          <Markdown text={entry.intro} />
        </div>
      )}
      <Field
        label={entry.title_label || t("work.portal.whatLabel")}
        hint={entry.title_label ? undefined : t("work.portal.whatHint")}
        required
      >
        <input className="field text-[16px] font-semibold" maxLength={500} value={f.title} onChange={set("title")} />
      </Field>
      {extra}
      <Field
        label={entry.desc_label || t("work.portal.needLabel")}
        hint={entry.desc_label ? undefined : t("work.portal.needHint")}
        required={entry.desc_required}
      >
        <textarea className="field min-h-40 leading-relaxed" value={f.description} onChange={set("description")} />
      </Field>
    </>
  );
}

/** Un passo del modulo: i dati della domanda e i campi del tipo scelti per la voce, nell'ordine. */
export function StepBody({
  entry,
  step,
  f,
  setF,
  custom,
  setCustom,
  units,
  myUnit,
}: {
  entry: EntryView;
  step: StepView;
  f: Form;
  setF: (f: Form) => void;
  custom: Record<string, unknown>;
  setCustom: (k: string, v: unknown) => void;
  units: NamedKey[];
  myUnit: string;
}) {
  const t = useT();
  const drivers = useDrivers();
  const facts = entryFacts(entry, f, custom, drivers);
  const set = (k: keyof Form) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  const std = step.fields.filter((x) => x.std && stdVisible(x, facts));
  const customViews = step.fields.flatMap((x) => (x.std ? [] : entry.fields.filter((v) => v.key === x.key)));
  const label = (s: StepField, def: string) => s.label || def;
  return (
    <>
      {step.intro && (
        <div className="max-w-2xl text-muted">
          <Markdown text={step.intro} />
        </div>
      )}
      {std.map((s) => {
        switch (s.key) {
          case "requesting_unit_id":
            return (
              <Field key={s.key} label={label(s, t("work.portal.unitLabel"))} hint={s.help} required={s.required}>
                <Select className="field" value={f.requesting_unit_id} onChange={set("requesting_unit_id")}>
                  <option value="">{t("work.portal.choose")}</option>
                  {units.map((u) => (
                    <option key={u.key} value={u.key}>
                      {u.name}
                    </option>
                  ))}
                </Select>
                {!!myUnit && f.requesting_unit_id === myUnit && (
                  <span className="text-[12.5px] text-muted">{t("todo.portal.unitFromProfile")}</span>
                )}
              </Field>
            );
          case "driver":
            return (
              <div key={s.key} className="flex flex-col gap-1.5">
                <Field label={label(s, t("work.portal.whyLabel"))} hint={s.help} required={s.required}>
                  <Select className="field" value={f.driver} onChange={set("driver")}>
                    <option value="">{t("work.portal.dontKnow")}</option>
                    {drivers.active.map(({ key: k, name: v }) => (
                      <option key={k} value={k}>
                        {v}
                      </option>
                    ))}
                  </Select>
                </Field>
                {/* Un esempio per voce: chi chiede non conosce la differenza tra «strategico» e «operativo». Le voci
                    aggiunte o rinominate dall'organizzazione si spiegano con il loro nome. */}
                {drivers.active.some((d) => d.standard) && (
                  <details className="text-[12.5px] text-muted">
                    <summary className="touch-44 cursor-pointer md:min-h-0">{t("portal.nuova.driverExamples")}</summary>
                    <ul className="m-0 mt-1 flex list-none flex-col gap-1 p-0">
                      {drivers.active
                        .filter((d) => d.standard)
                        .map((d) => (
                          <li key={d.key}>
                            <span className="font-semibold text-fg">{d.name}</span>:{" "}
                            {t(`portal.nuova.driverHint.${d.key}` as Key)}
                          </li>
                        ))}
                    </ul>
                  </details>
                )}
              </div>
            );
          case "desired_date":
            return (
              <Field
                key={s.key}
                label={label(s, t("work.portal.whenLabel"))}
                hint={s.help ?? t("work.portal.whenHint")}
                required={s.required}
              >
                <input type="date" className="field max-w-xs" value={f.desired_date} onChange={set("desired_date")} />
              </Field>
            );
          case "is_mandatory":
            return (
              <div key={s.key} className="flex flex-col gap-3 border-t border-hair pt-4">
                <label className="flex min-h-11 items-center gap-2">
                  <input
                    type="checkbox"
                    className="size-5 accent-[var(--accent)]"
                    checked={f.is_mandatory}
                    onChange={(e) => setF({ ...f, is_mandatory: e.target.checked })}
                  />
                  <span className="font-semibold">{label(s, t("work.portal.mandatory"))}</span>
                </label>
                {s.help && <span className="text-[12.5px] text-muted">{s.help}</span>}
              </div>
            );
          case "regulatory_deadline":
            return f.is_mandatory ? (
              <Field key={s.key} label={label(s, t("work.portal.deadlineLabel"))} hint={s.help} required={s.required}>
                <input
                  type="date"
                  className="field max-w-xs"
                  value={f.regulatory_deadline}
                  onChange={set("regulatory_deadline")}
                />
              </Field>
            ) : null;
        }
        return null;
      })}
      {customViews.length > 0 && (
        <div className="grid grid-cols-1 gap-x-8 gap-y-5 md:grid-cols-2">
          <CustomFieldsForm fields={customViews} values={custom} onChange={setCustom} facts={facts} />
        </div>
      )}
    </>
  );
}

const unitStep = (entry: EntryView) =>
  entry.steps.findIndex((s) => s.fields.some((x) => x.std && x.key === "requesting_unit_id"));
const unitRequired = (entry: EntryView) =>
  entry.steps.some((s) => s.fields.some((x) => x.std && x.key === "requesting_unit_id" && x.required));

/** Le voci che chi riceve la richiesta dovrebbe chiedere e che il modulo non rende obbligatorie: il bisogno raccontato e, se il modulo la chiede, l'unità. */
export function missingForSend(entry: EntryView, f: Form): ("need" | "unit")[] {
  const out: ("need" | "unit")[] = [];
  if (!entry.desc_required && !f.description.trim()) out.push("need");
  if (unitStep(entry) >= 0 && !unitRequired(entry) && !f.requesting_unit_id) out.push("unit");
  return out;
}

/** Le voci obbligatorie all'invio che mancano (il processo le chiede): non si può inviare lo stesso. */
export function requiredForSend(entry: EntryView, f: Form): ("need" | "unit")[] {
  const out: ("need" | "unit")[] = [];
  if (entry.desc_required && !f.description.trim()) out.push("need");
  if (unitStep(entry) >= 0 && unitRequired(entry) && !f.requesting_unit_id) out.push("unit");
  return out;
}

/** Il passo del modulo dove si compila la voce: 0 è «che cosa serve», poi i passi del modulo. */
export function stepOfMissing(entry: EntryView, m: "need" | "unit"): number {
  return m === "need" ? 0 : 1 + unitStep(entry);
}

/** «Controlla e invia»: il riepilogo di tutto ciò che si è scritto, con le voci vuote in evidenza («non indicata»). */
export function ReviewStep({
  entry,
  f,
  custom,
  units,
  files,
}: {
  entry: EntryView;
  f: Form;
  custom: Record<string, unknown>;
  units: NamedKey[];
  files?: PortalDraftFile[];
}) {
  const t = useT();
  const drivers = useDrivers();
  const facts = entryFacts(entry, f, custom, drivers);
  const none = t("portal.hints.notIndicated");
  // «req»: la voce è obbligatoria; le facoltative vuote si leggono in grigio, senza il puntino rosso.
  const rows: { label: string; value: string; req: boolean }[] = [
    { label: entry.title_label || t("work.portal.sumRequest"), value: f.title, req: true },
    { label: entry.desc_label || t("work.portal.sumNeed"), value: f.description.trim(), req: !!entry.desc_required },
  ];
  if (entry.sponsor === "requester")
    rows.push({
      label: t("portal.return.sponsor"),
      value: f.sponsor_name || t("portal.return.sponsorLater"),
      req: false,
    });
  // Nell'ordine dei passi e con le stesse etichette che il richiedente ha visto compilando.
  for (const st of entry.steps) {
    for (const sf of st.fields) {
      if (!stdVisible(sf, facts)) continue;
      if (sf.std) {
        const req = !!sf.required;
        if (sf.key === "requesting_unit_id")
          rows.push({
            label: sf.label || t("work.portal.unitLabel"),
            value: units.find((u) => u.key === f.requesting_unit_id)?.name ?? "",
            req,
          });
        else if (sf.key === "driver")
          rows.push({
            label: sf.label || t("work.portal.whyLabel"),
            value: f.driver ? drivers.name(f.driver) : "",
            req,
          });
        else if (sf.key === "desired_date")
          rows.push({
            label: sf.label || t("work.portal.whenLabel"),
            value: f.desired_date ? date(f.desired_date) : "",
            req,
          });
        else if (sf.key === "is_mandatory") {
          rows.push({
            label: sf.label || t("work.portal.mandatory"),
            value: f.is_mandatory
              ? f.regulatory_deadline
                ? t("work.portal.yesDeadline", { date: date(f.regulatory_deadline) })
                : t("work.portal.yes")
              : "",
            req,
          });
        }
        continue;
      }
      const fv = entry.fields.find((x) => x.key === sf.key);
      if (!fv || !visibleIn(fv, facts)) continue;
      const v = custom[sf.key];
      rows.push({
        label: fv.name,
        value: isEmpty(v)
          ? ""
          : (Array.isArray(v) ? (v as unknown[]) : [v])
              .map((x) => fv.options?.find((o) => o.id === x)?.name ?? String(x))
              .join(", "),
        req: !!sf.required,
      });
    }
  }
  if (files)
    rows.push({ label: t("portal.nuova.files.title"), value: files.map((x) => x.name).join(", "), req: false });
  return (
    <dl className="m-0 flex flex-col">
      {rows.map((r, i) => (
        <div
          key={`${r.label}-${i}`}
          className="grid grid-cols-1 gap-0.5 border-b border-hair py-2 sm:grid-cols-[160px_minmax(0,1fr)] sm:gap-4"
        >
          <dt className="text-muted">{r.label}</dt>
          <dd className={`m-0 break-words whitespace-pre-line ${r.value ? "" : "text-muted italic"}`}>
            {r.value ||
              (r.req ? (
                <>
                  <span className="text-flag not-italic" aria-hidden="true">
                    •{" "}
                  </span>
                  {none}
                </>
              ) : (
                t("portal.nuova.optionalEmpty")
              ))}
          </dd>
        </div>
      ))}
    </dl>
  );
}

/**
 * Lo sponsor nel modulo. Se la voce lo chiede al richiedente, si cerca per nome e si
 * sceglie (facoltativo: senza, lo indica il demand manager); altrimenti una riga dice chi lo indicherà.
 */
export function SponsorField({ entry, f, setF }: { entry: EntryView; f: Form; setF: (f: Form) => void }) {
  const t = useT();
  const [text, setText] = useState("");
  const [typed, setTyped] = useState("");
  useEffect(() => {
    const id = window.setTimeout(() => setTyped(text.trim()), 300);
    return () => window.clearTimeout(id);
  }, [text]);
  const found = useQuery({
    queryKey: ["portal", "people", typed],
    queryFn: () => reportApi.portalPeople(typed),
    enabled: entry.sponsor === "requester" && typed.length >= 2,
  });
  if (entry.sponsor !== "requester") {
    return entry.sponsor_text ? (
      <p className="m-0 border-l-2 border-hair pl-3 text-[13px] text-muted">{entry.sponsor_text}</p>
    ) : null;
  }
  if (f.sponsor_id) {
    return (
      <div className="flex flex-col gap-1.5" role="group" aria-label={t("portal.return.sponsor")}>
        <span className="label">{t("portal.return.sponsor")}</span>
        <span className="flex flex-wrap items-center gap-2">
          <span className="font-semibold">{f.sponsor_name || t("portal.return.sponsorChosen")}</span>
          <button type="button" className="btn py-1" onClick={() => setF({ ...f, sponsor_id: "", sponsor_name: "" })}>
            {t("portal.return.sponsorChange")}
          </button>
        </span>
        <span className="text-[12.5px] text-muted">{t("portal.return.sponsorHint")}</span>
      </div>
    );
  }
  const items = typed.length >= 2 ? (found.data?.items ?? []) : [];
  return (
    <div className="flex flex-col gap-1.5">
      <Field label={t("portal.return.sponsor")} hint={t("portal.return.sponsorHint")}>
        <input
          type="search"
          className="field max-w-md"
          placeholder={t("portal.return.sponsorSearch")}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
      </Field>
      {items.length > 0 && (
        <ul
          className="m-0 flex max-w-md list-none flex-col border border-hair p-0"
          aria-label={t("portal.return.sponsorResults")}
        >
          {items.map((p) => (
            <li key={p.key} className="border-b border-hair last:border-b-0">
              <button
                type="button"
                className="touch-44 w-full px-3 py-2 text-left hover:bg-sel/60"
                onClick={() => setF({ ...f, sponsor_id: p.key, sponsor_name: p.name })}
              >
                {p.name}
              </button>
            </li>
          ))}
        </ul>
      )}
      {typed.length >= 2 && found.data && items.length === 0 && (
        <span role="status" className="text-[12.5px] text-muted">
          {t("portal.return.sponsorNone", { text: typed })}
        </span>
      )}
    </div>
  );
}

/** Icone generiche delle carte del catalogo. */
export const ICONS = ["doc", "key", "shield", "briefcase", "tool", "people", "chart", "mail"] as const;
const PATHS: Record<string, string> = {
  doc: "M7 3h7l5 5v13H7zM14 3v5h5M10 13h6M10 17h6",
  key: "M15 9a4 4 0 1 1-3.5 6L5 15v-3h3v-2h2.5A4 4 0 0 1 15 9z",
  shield: "M12 3l7 3v6c0 4.5-3 7.5-7 9-4-1.500-7-4.500-7-9V6zM9 12l2 2 4-4",
  briefcase: "M4 8h16v11H4zM9 8V5h6v3M4 13h16",
  tool: "M14 6a4 4 0 0 0 5 5l-9 9a2 2 0 0 1-3-3l9-9a4 4 0 0 0-2-2zM16 4l4 4",
  people:
    "M9 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM3 20c0-3.500 2.500-6 6-6s6 2.500 6 6M17 9a2.500 2.500 0 1 0 0-5M17 14c2.500 0 4 2 4 5",
  chart: "M4 20V4M4 20h16M8 16v-4M12 16V8M16 16v-6",
  mail: "M3 6h18v12H3zM3 7l9 7 9-7",
};
export function CatalogIcon({ name, className = "size-6" }: { name: string; className?: string }) {
  return (
    <svg
      viewBox="0 0 24 24"
      className={className}
      fill="none"
      stroke="currentColor"
      strokeWidth="1.700"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d={PATHS[name] ?? PATHS.doc} />
    </svg>
  );
}

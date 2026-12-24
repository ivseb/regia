// Le regole di un grafico fatto da una persona: da che cosa parte, che cosa conta, come lo divide e come lo mostra.
// Le stesse combinazioni le controlla il server (internal/modules/report/charts/spec.go).
import { searchText } from "../routeSearch.ts";

export type ChartSource = "requests" | "projects" | "releases" | "hours" | "vulnerabilities";
export type ChartMeasure = "count" | "budget" | "age" | "late" | "spent" | "failed" | "hours" | "estimate" | "cost";
export type ChartBy =
  | "phase"
  | "team"
  | "unit"
  | "month"
  | "application"
  | "severity"
  | "type"
  | "signal"
  | "project"
  | "program"
  | "manager"
  | "outcome"
  | "person"
  | "request";
export type ChartForm = "bars" | "line" | "number" | "table";

export type ChartSpec = {
  source: ChartSource;
  measure: ChartMeasure;
  by: ChartBy;
  form: ChartForm;
  /** A che cosa ci si limita: un'unità, un'applicazione, un programma o un team, secondo la fonte. */
  filter?: string;
  /** Quanti mesi si guardano, compreso quello in corso: solo nelle fonti che contano ciò che è successo. */
  months?: number;
};

type Options = {
  measures: ChartMeasure[];
  by: ChartBy[];
  /** Per una misura, le divisioni che non hanno senso. */
  without?: Partial<Record<ChartMeasure, ChartBy[]>>;
  /** Il periodo proposto, in mesi, se la fonte ne ha uno. */
  months?: number;
};

export const FORMS: ChartForm[] = ["bars", "line", "number", "table"];
export const PERIODS = [1, 3, 6, 12];
export const SOURCES: ChartSource[] = ["requests", "projects", "releases", "hours", "vulnerabilities"];
export const OPTIONS: Record<ChartSource, Options> = {
  requests: { measures: ["count", "budget", "age"], by: ["phase", "team", "unit", "month"] },
  projects: { measures: ["count", "late", "spent"], by: ["signal", "project", "program", "manager", "month"] },
  releases: {
    measures: ["count", "failed"],
    by: ["month", "application", "team", "outcome"],
    without: { failed: ["outcome"] },
    months: 12,
  },
  hours: {
    measures: ["hours", "estimate", "cost"],
    by: ["request", "team", "person", "month"],
    without: { estimate: ["month", "person"] },
    months: 3,
  },
  vulnerabilities: { measures: ["count", "age"], by: ["application", "severity", "type", "team", "month"] },
};

/** Le misure che sono una percentuale di un intero. */
export const isShare = (m: ChartMeasure) => m === "spent" || m === "failed" || m === "estimate";

/** Una divisione che la misura scelta non sa fare. */
export const cannotSplit = (s: Pick<ChartSpec, "source" | "measure">, by: ChartBy) =>
  !!OPTIONS[s.source].without?.[s.measure]?.includes(by);

/** La chiave del gruppo con ciò che è arrivato prima dei mesi mostrati. */
export const EARLIER = "earlier";
/** La chiave del gruppo con ciò che finisce dopo i mesi mostrati. */
export const LATER = "later";
export const isMonth = (key: string) => /^\d{4}-\d{2}$/.test(key);

const one = <T extends string>(list: readonly T[], v: unknown): T => list.find((x) => x === v) ?? list[0];

/** Un grafico sempre calcolabile: ciò che la fonte non sa contare torna alla prima scelta; la linea vuole il tempo. */
export function normalize(s: { [K in keyof ChartSpec]?: unknown }): ChartSpec {
  const source = one(SOURCES, s.source);
  const { measures, by: groups, months } = OPTIONS[source];
  const measure = one(measures, s.measure);
  const by = one(
    groups.filter((b) => !cannotSplit({ source, measure }, b)),
    s.by,
  );
  // Il tempo si legge in linea, se nessuno ha scelto altro.
  const form = s.form === undefined && by === "month" ? "line" : one(FORMS, s.form);
  const filter = searchText(s.filter);
  return {
    source,
    measure,
    by,
    form: form === "line" && by !== "month" ? "bars" : form,
    ...(filter ? { filter } : {}),
    ...(months ? { months: PERIODS.find((n) => n === Number(s.months)) ?? months } : {}),
  };
}

/** Cambia una scelta. Dividere per mese propone la linea; cambiare fonte riparte dalle scelte della nuova. */
export function change(s: ChartSpec, patch: Partial<ChartSpec>): ChartSpec {
  const moved = patch.source && patch.source !== s.source;
  const next = normalize(moved ? { source: patch.source, form: s.form } : { ...s, ...patch });
  return next.by === "month" && next.form === "bars" && (moved || s.by !== "month") ? { ...next, form: "line" } : next;
}

/** I parametri di GET /charts/data: anche il testo salvato con il grafico. */
export function chartQuery(s: ChartSpec): string {
  const p = new URLSearchParams({ source: s.source, measure: s.measure, by: s.by });
  if (s.filter) p.set("filter", s.filter);
  if (s.months) p.set("months", String(s.months));
  return p.toString();
}

/** Un grafico salvato: la query dice che cosa conta, le impostazioni come lo mostra. */
export function fromSaved(v: { query: string; settings?: { form?: string } }): ChartSpec {
  return normalize({ ...Object.fromEntries(new URLSearchParams(v.query)), form: v.settings?.form });
}

export const sameChart = (a: ChartSpec, b: ChartSpec) => chartQuery(a) === chartQuery(b) && a.form === b.form;

export type ChartSearch = Partial<ChartSpec> & {
  /** Il grafico salvato che si sta modificando. */
  v?: string;
  /** La vista della pagina iniziale da cui si è partiti: è la proposta di dove metterlo. */
  view?: string;
};

export function validateChart(s: Record<string, unknown>): ChartSearch {
  const v = searchText(s.v);
  const view = searchText(s.view);
  const known = ["source", "measure", "by", "form"].some((k) => searchText(s[k]));
  return { ...(known ? normalize(s) : {}), ...(v ? { v } : {}), ...(view ? { view } : {}) };
}

// Le regole di un grafico fatto da una persona: da che cosa parte, che cosa conta, come lo divide e come lo mostra.
// Le stesse combinazioni le controlla il server (internal/modules/report/charts/spec.go).
import { searchText } from "../routeSearch.ts";

export type ChartSource = "requests" | "vulnerabilities";
export type ChartMeasure = "count" | "budget" | "age";
export type ChartBy = "phase" | "team" | "unit" | "month" | "application" | "severity";
export type ChartForm = "bars" | "line" | "number" | "table";

export type ChartSpec = {
  source: ChartSource;
  measure: ChartMeasure;
  by: ChartBy;
  form: ChartForm;
  /** L'unità (richieste) o l'applicazione (vulnerabilità) a cui limitarsi. */
  filter?: string;
};

export const FORMS: ChartForm[] = ["bars", "line", "number", "table"];
export const SOURCES: ChartSource[] = ["requests", "vulnerabilities"];
export const OPTIONS: Record<ChartSource, { measures: ChartMeasure[]; by: ChartBy[] }> = {
  requests: { measures: ["count", "budget", "age"], by: ["phase", "team", "unit", "month"] },
  vulnerabilities: { measures: ["count", "age"], by: ["application", "severity", "team", "month"] },
};

/** La chiave del gruppo con ciò che è arrivato prima dei mesi mostrati. */
export const EARLIER = "earlier";

const one = <T extends string>(list: readonly T[], v: unknown): T => list.find((x) => x === v) ?? list[0];

/** Un grafico sempre calcolabile: ciò che la fonte non sa contare torna alla prima scelta; la linea vuole il tempo. */
export function normalize(s: { [K in keyof ChartSpec]?: unknown }): ChartSpec {
  const source = one(SOURCES, s.source);
  const by = one(OPTIONS[source].by, s.by);
  const form = one(FORMS, s.form);
  const filter = searchText(s.filter);
  return {
    source,
    measure: one(OPTIONS[source].measures, s.measure),
    by,
    form: form === "line" && by !== "month" ? "bars" : form,
    ...(filter ? { filter } : {}),
  };
}

/** Cambia una scelta. Dividere per mese propone la linea; cambiare fonte toglie il filtro, che non le appartiene. */
export function change(s: ChartSpec, patch: Partial<ChartSpec>): ChartSpec {
  const next = { ...s, ...patch };
  if (patch.source && patch.source !== s.source) delete next.filter;
  if (patch.by === "month" && s.by !== "month" && s.form === "bars") next.form = "line";
  return normalize(next);
}

/** I parametri di GET /charts/data: anche il testo salvato con il grafico. */
export function chartQuery(s: ChartSpec): string {
  const p = new URLSearchParams({ source: s.source, measure: s.measure, by: s.by });
  if (s.filter) p.set("filter", s.filter);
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

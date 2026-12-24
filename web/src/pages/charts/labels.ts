// I nomi scritti in un grafico: titolo, gruppi e valori nella lingua di chi guarda.
import { SEV_NAME } from "../../api/vulnApi";
import type { ChartData, ChartGroup, Share } from "../../api/chartsApi";
import { tr, type Key } from "../../i18n/core";
import { fmtCurrency, fmtDate, fmtNumber } from "../../i18n/format";
import { EARLIER, isMonth, isShare, LATER, type ChartSpec, type ChartSource } from "../../lib/charts";

type Said = Pick<ChartSpec, "source" | "measure">;

/** Per ogni fonte, il nome della misura fra le scelte e nel titolo. */
const NAMES: Record<ChartSource, Partial<Record<ChartSpec["measure"], { choice: Key; title: Key }>>> = {
  requests: {
    count: { choice: "charts.measure.count", title: "charts.title.requests.count" },
    budget: { choice: "charts.measure.budget", title: "charts.title.requests.budget" },
    age: { choice: "charts.measure.age.requests", title: "charts.title.requests.age" },
  },
  projects: {
    count: { choice: "charts.measure.count.projects", title: "charts.title.projects.count" },
    late: { choice: "charts.measure.late", title: "charts.title.projects.late" },
    spent: { choice: "charts.measure.spent", title: "charts.title.projects.spent" },
  },
  releases: {
    count: { choice: "charts.measure.count.releases", title: "charts.title.releases.count" },
    failed: { choice: "charts.measure.failed", title: "charts.title.releases.failed" },
  },
  hours: {
    hours: { choice: "charts.measure.hours", title: "charts.title.hours.hours" },
    estimate: { choice: "charts.measure.estimate", title: "charts.title.hours.estimate" },
    cost: { choice: "charts.measure.cost", title: "charts.title.hours.cost" },
  },
  vulnerabilities: {
    count: { choice: "charts.measure.count", title: "charts.title.vulnerabilities.count" },
    age: { choice: "charts.measure.age.vulnerabilities", title: "charts.title.vulnerabilities.age" },
  },
};

const MONTH_TITLE: Record<ChartSource, Key> = {
  requests: "charts.titleBy.month",
  vulnerabilities: "charts.titleBy.month",
  projects: "charts.titleBy.month.end",
  releases: "charts.titleBy.month.plain",
  hours: "charts.titleBy.month.plain",
};

/** «Richieste aperte per fase», «Rilasci in produzione per mese, ultimi 12 mesi»; per un numero solo il
 * raggruppamento non conta. `own`: le ore contate sono solo quelle di chi guarda. */
export function chartTitle(s: ChartSpec, own = false): string {
  // Un progetto per barra: non c'è una media, e «dei progetti per progetto» non si legge.
  if (s.measure === "late" && s.by === "project" && s.form !== "number") return tr("charts.title.lateEach");
  const what =
    own && (s.measure === "hours" || s.measure === "estimate")
      ? tr(`charts.title.own.${s.measure}`)
      : tr(NAMES[s.source][s.measure]?.title ?? `charts.source.${s.source}`);
  const by = s.by === "month" ? MONTH_TITLE[s.source] : (`charts.titleBy.${s.by}` as const);
  const title = s.form === "number" ? what : tr(by, { title: what });
  return s.months ? tr("charts.titlePeriod", { title, period: periodName(s.months).toLowerCase() }) : title;
}

export const periodName = (months: number) => tr("charts.period.last", { count: months });

export const measureName = (s: Said) => tr(NAMES[s.source][s.measure]?.choice ?? "charts.measure.count");

export const countText = (s: Pick<ChartSpec, "source">, count: number) => tr(`charts.count.${s.source}`, { count });

export const monthName = (key: string, short = false) =>
  fmtDate(`${key}-15T12:00:00Z`, short ? { month: "short" } : { month: "long", year: "numeric" });

export function groupName(s: ChartSpec, g: Pick<ChartGroup, "key" | "label">, state: (name: string) => string): string {
  if (g.key === EARLIER) return tr("charts.earlier");
  if (g.key === LATER) return tr("charts.later");
  if (s.by === "month") return g.key ? monthName(g.key) : tr("charts.none.month");
  if (s.by === "severity") return SEV_NAME[g.key] ?? g.key;
  if (s.by === "type") return tr(`vulnerabilities.kind.${g.key}` as Key);
  if (s.by === "signal") return tr(`charts.signal.${g.key}` as Key);
  if (s.by === "outcome") return outcomeName(g.key);
  if (!g.label) return tr(`charts.none.${s.by}`);
  return s.by === "phase" ? state(g.label) : g.label;
}

export const outcomeName = (key: string) => tr(`charts.outcome.${key}` as Key);

const euro = (cents: number) => fmtCurrency(cents / 100, "EUR", { maximumFractionDigits: 0 });
/** Un numero con la sua parola: «4,3 giorni». `count` sceglie singolare o plurale, `n` si legge. */
const said = (key: "charts.days" | "charts.hours", v: number) => tr(key, { count: v, n: fmtNumber(v) });
export const days = (v: number) => said("charts.days", v);
const hours = (minutes: number) => said("charts.hours", Math.round(minutes / 6) / 10);
const percent = (v: number) => `${fmtNumber(v, { maximumFractionDigits: 0 })}%`;

/** Un valore scritto per intero: quante, quanti euro, quanti giorni, quante ore o che percentuale. */
export function valueText(s: Pick<ChartSpec, "measure">, v: number): string {
  switch (s.measure) {
    case "budget":
    case "cost":
      return euro(v);
    case "age":
    case "late":
      return days(v);
    case "hours":
      return hours(v);
    case "spent":
    case "failed":
    case "estimate":
      return percent(v);
  }
  return fmtNumber(v);
}

/** Lo stesso valore accanto a una griglia, dove lo spazio è poco. */
export function axisText(s: Pick<ChartSpec, "measure">, v: number): string {
  if (s.measure === "budget" || s.measure === "cost")
    return fmtCurrency(v / 100, "EUR", { notation: "compact", maximumFractionDigits: 1 });
  if (isShare(s.measure)) return percent(v);
  if (s.measure === "hours") return fmtNumber(v / 60, { maximumFractionDigits: 1 });
  return fmtNumber(v, { maximumFractionDigits: 1 });
}

/** Da che cosa nasce una percentuale: «362.700 € di 390.000 €», «3 su 13», «350 ore su 300 stimate». */
export function shareText(s: Pick<ChartSpec, "measure">, g: Share): string | undefined {
  const [part, whole] = [g.part ?? 0, g.whole ?? 0];
  if (s.measure === "spent") return tr("charts.share.spent", { part: euro(part), whole: euro(whole) });
  if (s.measure === "failed") return tr("charts.share.failed", { part: fmtNumber(part), whole: fmtNumber(whole) });
  if (s.measure === "estimate")
    return tr("charts.share.estimate", {
      part: hours(part),
      whole: fmtNumber(whole / 60, { maximumFractionDigits: 0 }),
    });
}

/** Quanto c'è nel gruppo premuto: per le ore si legge la loro somma, per il resto quante voci sono. */
export function groupTotal(s: ChartSpec, g: ChartGroup, items: number): string {
  if (s.source !== "hours") return countText(s, items);
  return s.measure === "estimate" ? hours(g.part ?? 0) : valueText(s, g.value);
}

/** Una riga che dice quanto c'è in tutto, sotto il titolo. */
export function totalText(s: ChartSpec, d: ChartData): string {
  const count = countText(s, d.count);
  if (s.measure === "failed") return tr("charts.totalFailed", { part: fmtNumber(d.part ?? 0), count });
  const share = shareText(s, d);
  if (share) return tr("charts.totalShare", { count, share });
  return s.source === "hours" ? tr("charts.totalHours", { value: valueText(s, d.total), count }) : count;
}

/** Che cosa bisogna sapere per non leggere male il grafico. */
export function notesOf(s: ChartSpec, d: ChartData): string[] {
  const now = d.groups.filter((g) => isMonth(g.key)).at(-1)?.key;
  // A grafico vuoto restano solo le note che dicono perché: niente rimandi a righe e barre che non ci sono.
  const some = d.count > 0;
  return [
    !!d.partial && tr("charts.note.partial"),
    s.measure === "late" && tr("charts.note.late"),
    some && s.form === "bars" && s.measure === "spent" && tr("charts.note.bar.spent"),
    some && s.form === "bars" && s.measure === "estimate" && tr("charts.note.bar.estimate"),
    s.measure === "spent" && tr("charts.note.spent"),
    s.measure === "failed" && tr("charts.note.failed"),
    some && s.source === "releases" && s.measure === "count" && s.by !== "outcome" && tr("charts.note.releases"),
    s.measure === "estimate" && tr("charts.note.estimate"),
    s.measure === "cost" && !!d.unpriced && tr("charts.note.unpriced", { value: hours(d.unpriced) }),
    s.months && s.by === "month" && s.form !== "number" && now && tr("charts.note.now", { month: monthName(now) }),
    d.scope && tr(`charts.scopeHours.${d.scope}`),
  ].filter((x): x is string => !!x);
}

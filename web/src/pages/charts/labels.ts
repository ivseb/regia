// I nomi scritti in un grafico: titolo, gruppi e valori nella lingua di chi guarda.
import { SEV_NAME } from "../../api/vulnApi";
import type { ChartGroup } from "../../api/chartsApi";
import { tr } from "../../i18n/core";
import { fmtCurrency, fmtDate, fmtNumber } from "../../i18n/format";
import { EARLIER, type ChartSpec } from "../../lib/charts";

/** «Richieste aperte per fase»; per un numero solo il raggruppamento non conta. */
export function chartTitle(s: ChartSpec): string {
  // La fonte e la misura sono già normalizzate: il budget esiste solo per le richieste.
  const title =
    s.source === "requests"
      ? tr(`charts.title.requests.${s.measure}`)
      : tr(`charts.title.vulnerabilities.${s.measure === "age" ? "age" : "count"}`);
  return s.form === "number" ? title : tr(`charts.titleBy.${s.by}`, { title });
}

export const measureName = (s: Pick<ChartSpec, "source" | "measure">) =>
  s.measure === "age" ? tr(`charts.measure.age.${s.source}`) : tr(`charts.measure.${s.measure}`);

export const countText = (s: ChartSpec, count: number) => tr(`charts.count.${s.source}`, { count });

export const monthName = (key: string, short = false) =>
  fmtDate(`${key}-15T12:00:00Z`, short ? { month: "short" } : { month: "long", year: "numeric" });

export function groupName(s: ChartSpec, g: Pick<ChartGroup, "key" | "label">, state: (name: string) => string): string {
  if (s.by === "month") return g.key === EARLIER ? tr("charts.earlier") : monthName(g.key);
  if (s.by === "severity") return SEV_NAME[g.key] ?? g.key;
  if (!g.label) return tr(`charts.none.${s.by}`);
  return s.by === "phase" ? state(g.label) : g.label;
}

/** Un valore scritto per intero: quante, quanti euro, quanti giorni. */
export function valueText(s: Pick<ChartSpec, "measure">, v: number): string {
  if (s.measure === "budget") return fmtCurrency(v / 100, "EUR", { maximumFractionDigits: 0 });
  if (s.measure === "age") return tr("charts.days", { count: v });
  return fmtNumber(v);
}

/** Lo stesso valore accanto a una griglia, dove lo spazio è poco. */
export const axisText = (s: Pick<ChartSpec, "measure">, v: number) =>
  s.measure === "budget"
    ? fmtCurrency(v / 100, "EUR", { notation: "compact", maximumFractionDigits: 1 })
    : fmtNumber(v, { maximumFractionDigits: 1 });

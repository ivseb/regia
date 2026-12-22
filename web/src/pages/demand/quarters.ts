// Trimestri della stima di massima nel tempo di una richiesta (demand/period.go): «2027-Q1».
import type { Bound } from "../../i18n/core";

type TFn = Bound["t"];

/** «T1 2027». */
export const quarterLabel = (q: string, t: TFn) => t("requestData.quarter", { n: q.slice(6), year: q.slice(0, 4) });

/** «T1 2027», «T1 – T3 2027» nello stesso anno, «T4 2026 – T2 2027» a cavallo; "" se il periodo manca. */
export function periodLabel(from: string | null | undefined, to: string | null | undefined, t: TFn): string {
  if (!from || !to) return "";
  if (from === to) return quarterLabel(from, t);
  if (from.slice(0, 4) === to.slice(0, 4))
    return t("requestData.periodSameYear", { from: from.slice(6), to: to.slice(6), year: to.slice(0, 4) });
  return t("requestData.periodRange", { from: quarterLabel(from, t), to: quarterLabel(to, t) });
}

/** I trimestri tra cui scegliere: dall'anno in corso a tre anni dopo, più quelli già scritti. */
export function quarterOptions(now: Date, keep: (string | null | undefined)[]): string[] {
  const all = new Set<string>();
  for (let y = now.getFullYear(); y <= now.getFullYear() + 3; y++) for (let n = 1; n <= 4; n++) all.add(`${y}-Q${n}`);
  for (const k of keep) if (k) all.add(k);
  return [...all].sort();
}

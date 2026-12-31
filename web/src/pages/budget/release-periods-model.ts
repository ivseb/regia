// I periodi di sblocco di un esercizio mentre si scrivono (ReleasePeriods.tsx), senza interfaccia.
import type { ReleasePeriod, ReleasePlan } from "../../api/fundsApi";

type Bounds = Pick<ReleasePlan, "start_date" | "end_date">;

/** Perché un periodo non si può salvare; null se va bene. */
export function periodProblem(
  p: ReleasePeriod,
  others: ReleasePeriod[],
  year: Bounds,
): "missing" | "order" | "outside" | "same" | null {
  if (!p.starts_on || !p.ends_on) return "missing";
  if (p.ends_on < p.starts_on) return "order";
  if (p.starts_on < year.start_date || p.ends_on > year.end_date) return "outside";
  return others.some((o) => o.starts_on === p.starts_on) ? "same" : null;
}

const iso = (y: number, m: number, d: number) => new Date(Date.UTC(y, m, d)).toISOString().slice(0, 10);

/** Il periodo da proporre premendo «Aggiungi»: il primo mese intero dopo l'ultimo, o il primo mese libero dell'esercizio. */
export function nextPeriod(periods: ReleasePeriod[], year: Bounds): ReleasePeriod | null {
  const [y, m] = year.start_date.split("-").map(Number);
  const months: ReleasePeriod[] = [];
  for (let i = 0; i < 24; i++) {
    const first = iso(y, m - 1 + i, 1);
    if (first > year.end_date) break;
    const last = iso(y, m + i, 0);
    months.push({
      starts_on: first < year.start_date ? year.start_date : first,
      ends_on: last > year.end_date ? year.end_date : last,
    });
  }
  const latest = periods.reduce((x, p) => (p.ends_on > x ? p.ends_on : x), "");
  const free = months.filter((x) => !periods.some((p) => p.starts_on <= x.ends_on && p.ends_on >= x.starts_on));
  return free.find((x) => x.starts_on > latest) ?? free[0] ?? null;
}

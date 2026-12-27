import type { ClosureLine } from "../../api";

const OUTCOMES = ["return", "carry", "lapse"] as const;
export type ClosingColumn = (typeof OUTCOMES)[number];

/** Le aree da guardare: chi non ha avuto soldi e non ne ha usati non cambia con la chiusura. */
export const closingRows = (lines: ClosureLine[]) =>
  lines.filter((l) => l.allocated_cents || l.committed_cents || l.open_orders_cents || l.over_cents);

/** Le colonne con almeno un importo: con la regola di serie i soldi tornano soltanto. */
export const closingColumns = (rows: ClosureLine[]): ClosingColumn[] =>
  OUTCOMES.filter((c) => rows.some((l) => l[`${c}_cents`] > 0));

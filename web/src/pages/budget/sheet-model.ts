import type { Budget } from "../../api";
import type { RequestSheet, SheetArea } from "../../api/budgetSheetApi";
import { amountText, parseAmount } from "../../lib/money.ts";

/** Una voce come la si scrive. `period` arriva da una voce salvata: qui non si cambia. */
export type LineText = { id?: string; category: string; amount: string; note: string; period?: string | null };

/** Una voce vuota: la categoria la sceglie chi scrive, tranne quando ce n'è una sola. */
export const newLine = (categories: RequestSheet["categories"]): LineText => ({
  category: categories.length === 1 ? categories[0].id : "",
  amount: "",
  note: "",
});

/** Le voci da cui si parte: quelle del budget che c'è, oppure una vuota. */
export function startLines(sheet: Pick<RequestSheet, "budget" | "categories">): LineText[] {
  const lines = sheet.budget?.lines ?? [];
  if (lines.length === 0) return [newLine(sheet.categories)];
  return lines.map((l) => ({
    id: l.id,
    category: l.cost_category_id,
    amount: amountText(l.amount_cents),
    note: l.note ?? "",
    period: l.period,
  }));
}

/** Quanto pesa una voce sull'area: niente, se è di un mese fuori dal suo periodo. */
function weighs(period: string | null | undefined, area: SheetArea) {
  if (!period) return true;
  const month = period.slice(0, 7);
  return month >= area.start_date.slice(0, 7) && month <= area.end_date.slice(0, 7);
}

/** Il totale delle voci; `ready` è falso se manca un importo o una categoria, o se un importo non si legge. */
export function linesTotal(lines: LineText[]): { cents: number; ready: boolean } {
  const read = lines.map((l) => parseAmount(l.amount));
  return {
    cents: read.reduce<number>((sum, v) => sum + (v ?? 0), 0),
    ready: read.length > 0 && read.every((v, i) => v != null && v > 0 && lines[i].category !== ""),
  };
}

export type AreaRow = {
  kind: "divided" | "taken" | "restricted" | "others";
  title?: string;
  count?: number;
  cents: number;
};
export type AreaView = {
  rows: AreaRow[];
  mine: number;
  /** Quanto resta all'area dopo questa richiesta; negativo se manca. */
  left: number;
  /** Quanto manca ancora da chiedere, tolto ciò che è già stato chiesto. */
  toAsk: number;
  /** Le altre richieste in attesa, insieme a questa, chiedono più di quanto resta. */
  crowded: boolean;
};

const NAMED = 3;

/** I soldi dell'area mentre si scrive: le righe sottratte sommano sempre a ciò che il server conta. */
export function areaView(area: SheetArea, lines: LineText[]): AreaView {
  const mine = lines
    .filter((l) => weighs(l.period, area))
    .reduce((sum, l) => sum + Math.max(0, parseAmount(l.amount) ?? 0), 0);
  const rows: AreaRow[] = [];
  if (area.divided_cents > 0) rows.push({ kind: "divided", cents: area.divided_cents });
  const named = area.taken.length > NAMED + 1 ? area.taken.slice(0, NAMED) : area.taken;
  for (const w of named)
    rows.push(
      w.restricted ? { kind: "restricted", cents: w.cents } : { kind: "taken", title: w.title, cents: w.cents },
    );
  const rest = area.taken_cents - named.reduce((sum, w) => sum + w.cents, 0);
  if (rest > 0) rows.push({ kind: "others", count: area.taken.length - named.length, cents: rest });
  const left = area.allocated_cents - area.divided_cents - area.taken_cents - mine;
  return {
    rows,
    mine,
    left,
    toAsk: Math.max(0, -left - area.asked_cents),
    crowded: left >= 0 && area.pending_cents > left,
  };
}

/** Le voci del budget in sola lettura: con lo stesso ordine con cui sono state scritte. */
export function budgetLines(b: Budget, categories: RequestSheet["categories"]) {
  const names = new Map(categories.map((c) => [c.id, c.name]));
  return (b.lines ?? []).map((l) => ({
    id: l.id,
    name: l.category || names.get(l.cost_category_id) || "",
    note: l.note ?? "",
    cents: l.amount_cents,
  }));
}

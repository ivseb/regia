import type { Budget, BudgetDecided, LaterAmount } from "../../api";
import type { RequestSheet, SheetArea } from "../../api/budgetSheetApi";
import { amountText, parseAmount } from "../../lib/money.ts";

/**
 * Una voce come la si scrive. `period` arriva da una voce salvata: qui non si cambia. `later` sono gli importi degli anni
 * dopo quello del budget, dal primo: ogni voce ne ha lo stesso numero.
 */
export type LineText = {
  id?: string;
  category: string;
  amount: string;
  note: string;
  period?: string | null;
  later?: string[];
};

/** Una voce vuota: la categoria la sceglie chi scrive, tranne quando ce n'è una sola. */
export const newLine = (categories: RequestSheet["categories"]): LineText => ({
  category: categories.length === 1 ? categories[0].id : "",
  amount: "",
  note: "",
});

/**
 * Le voci da cui si parte: quelle del budget che c'è, oppure una con l'importo deciso nella campagna, così la decisione non
 * si perde se il budget si scrive dopo; altrimenti una vuota.
 */
export function startLines(
  sheet: Pick<RequestSheet, "budget" | "categories"> & Partial<Pick<RequestSheet, "decided">>,
): LineText[] {
  const lines = sheet.budget?.lines ?? [];
  if (lines.length === 0) {
    const line = newLine(sheet.categories);
    const won = sheet.decided?.inside ? sheet.decided : null;
    if (!won) return [line];
    return [
      {
        ...line,
        amount: amountText(won.amount_cents),
        ...(won.later_cents > 0 && { later: [amountText(won.later_cents)] }),
      },
    ];
  }
  const years = Math.max(0, ...lines.flatMap((l) => (l.later ?? []).map((y) => y.offset)));
  return lines.map((l) => ({
    id: l.id,
    category: l.cost_category_id,
    amount: amountText(l.amount_cents),
    note: l.note ?? "",
    period: l.period,
    later: Array.from({ length: years }, (_, i) => amountText(l.later?.find((y) => y.offset === i + 1)?.amount_cents)),
  }));
}

/** Quanti anni dopo quello del budget si stanno scrivendo. */
export const laterCount = (lines: LineText[]) => Math.max(0, ...lines.map((l) => l.later?.length ?? 0));

/** Aggiunge o toglie anni in fondo, in tutte le voci. */
export const setLaterCount = (lines: LineText[], count: number): LineText[] =>
  lines.map((l) => ({ ...l, later: Array.from({ length: count }, (_, i) => l.later?.[i] ?? "") }));

/** Gli importi degli anni dopo di una voce, come li vuole il server; un campo vuoto è zero. */
export const laterAmounts = (l: LineText): LaterAmount[] =>
  (l.later ?? []).map((text, i) => ({ offset: i + 1, amount_cents: parseAmount(text) ?? 0 }));

/** Quanto pesa una voce sull'area: niente, se è di un mese fuori dal suo periodo. */
function weighs(period: string | null | undefined, area: SheetArea) {
  if (!period) return true;
  const month = period.slice(0, 7);
  return month >= area.start_date.slice(0, 7) && month <= area.end_date.slice(0, 7);
}

/**
 * I totali delle voci: dell'anno del budget, di ogni anno dopo e in tutto. `ready` è falso se una voce non ha un importo in
 * nessun anno o non ha una categoria, se un importo non si legge o se nell'anno del budget non si chiede niente.
 */
export function linesTotal(lines: LineText[]): { cents: number; later: number[]; all: number; ready: boolean } {
  const read = lines.map((l) => [l.amount, ...(l.later ?? [])].map((text) => (text.trim() ? parseAmount(text) : 0)));
  const years = Array.from({ length: 1 + laterCount(lines) }, (_, y) =>
    read.reduce((sum, line) => sum + Math.max(0, line[y] ?? 0), 0),
  );
  return {
    cents: years[0],
    later: years.slice(1),
    all: years.reduce((sum, v) => sum + v, 0),
    ready:
      years[0] > 0 &&
      read.every((line, i) => line.every((v) => v != null && v >= 0) && line.some(Boolean) && lines[i].category !== ""),
  };
}

/** Chi paga si propone su quanto costa in tutto: il fondo con la soglia più alta superata, altrimenti l'area della richiesta. */
export function proposedPayer(areas: SheetArea[], cost: number): SheetArea | undefined {
  const over = (a: SheetArea) => a.propose_over_cents ?? 0;
  return (
    areas.filter((a) => a.kind === "fund" && cost > over(a)).sort((a, b) => over(b) - over(a))[0] ??
    areas.find((a) => a.own)
  );
}

/** Il fondo che ha dato i soldi nella campagna: paga lui anche se, ridotto, il lavoro costa meno della sua soglia. */
export const wonFund = (sheet: Pick<RequestSheet, "areas" | "decided">): SheetArea | undefined =>
  sheet.decided?.inside && sheet.decided.fund_id
    ? sheet.areas.find((a) => a.fund_id === sheet.decided?.fund_id)
    : undefined;

/** Quanto si chiede in più di ciò che la campagna ha deciso; zero se non ha deciso niente. */
export const beyondDecision = (decided: BudgetDecided | null | undefined, cents: number): number =>
  decided ? Math.max(0, cents - decided.amount_cents - decided.later_cents) : 0;

export type AreaRow = {
  kind: "divided" | "taken" | "restricted" | "others" | "promised";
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
  if (area.promised_cents > 0) rows.push({ kind: "promised", cents: area.promised_cents });
  const left = area.allocated_cents - area.divided_cents - area.taken_cents - area.promised_cents - mine;
  return {
    rows,
    mine,
    left,
    toAsk: Math.max(0, -left - area.asked_cents),
    crowded: left >= 0 && area.pending_cents > left,
  };
}

/** Quanto costa il budget in ogni anno dopo il suo, con il nome dell'anno; gli anni a zero non ci sono. */
export function laterTotals(b: Budget): { name: string; cents: number }[] {
  const sums = new Map<number, number>();
  for (const l of b.lines ?? [])
    for (const y of l.later ?? []) sums.set(y.offset, (sums.get(y.offset) ?? 0) + y.amount_cents);
  return [...sums]
    .filter(([, cents]) => cents > 0)
    .sort(([a], [c]) => a - c)
    .map(([offset, cents]) => ({ name: b.later_years?.[offset - 1] ?? `+${offset}`, cents }));
}

/** Le voci del budget in sola lettura: con lo stesso ordine con cui sono state scritte. */
export function budgetLines(b: Budget, categories: RequestSheet["categories"]) {
  const names = new Map(categories.map((c) => [c.id, c.name]));
  return (b.lines ?? []).map((l) => ({
    id: l.id,
    name: l.category || names.get(l.cost_category_id) || "",
    note: l.note ?? "",
    cents: l.amount_cents,
    later: l.later ?? [],
  }));
}

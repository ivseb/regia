import type { LineInput } from "../../api";
import type { SourceLine } from "../budget/BudgetSource";
import { amountText, parseAmount } from "../../lib/money";

export type EditLine = {
  cost_category_id: string;
  funding_source_id: string;
  period: string;
  amount: string;
  note: string;
};

export const toEdit = (l: {
  cost_category_id: string;
  funding_source_id: string | null;
  period: string | null;
  amount_cents: number;
  note: string | null;
}): EditLine => ({
  cost_category_id: l.cost_category_id,
  funding_source_id: l.funding_source_id ?? "",
  period: l.period ? l.period.slice(0, 7) : "",
  amount: amountText(l.amount_cents),
  note: l.note ?? "",
});
export const fromEdit = (l: EditLine): LineInput => ({
  cost_category_id: l.cost_category_id,
  funding_source_id: l.funding_source_id || null,
  period: l.period || null,
  amount_cents: parseAmount(l.amount) ?? 0,
  note: l.note || null,
});

export const sourceLines = (ls: EditLine[]): SourceLine[] =>
  ls.map((l) => ({ period: l.period, cents: parseAmount(l.amount) ?? 0 }));

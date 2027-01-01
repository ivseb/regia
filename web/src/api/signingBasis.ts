import type { EstimateBasis } from "./estimateBasis";

/** La stima proposta da chi conosce il lavoro; `same`: conferma quella che c'è, sono i soldi a non bastare. */
export type Objection = {
  by: string;
  low_cents: number | null;
  high_cents: number;
  reason: string;
  same?: boolean;
  declined?: string;
  declined_by?: string;
};

/** Ciò che serve a chi firma un budget oltre alle righe. */
export type SigningBasis = {
  /** Quanto si firma, anni dopo compresi. */
  amount_cents: number;
  estimate?: EstimateBasis & { below_min: boolean };
  objection?: Objection;
  spent_cents?: number;
  ordered_cents?: number;
  /** Chi paga: quanto gli resta prima di questa firma, quanto ne prende e quanto aspettano gli altri. */
  payer?: { name: string; free_cents: number; need_cents: number; pending_cents: number };
};

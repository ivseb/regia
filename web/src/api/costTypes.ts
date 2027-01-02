import { type BudgetOverrun } from "./financeTypes";

export type CostEntry = {
  /** Solo nella risposta alla creazione: con questa voce speso e impegnato superano il budget approvato. */
  budget_overrun?: BudgetOverrun;
  id: string;
  element_id: string;
  element_key: string;
  element_title: string;
  /** Riguarda un elemento riservato che chi guarda non vede: chiave, titolo e testi arrivano vuoti, gli importi no. */
  restricted?: boolean;
  cost_category_id: string;
  category: string;
  nature: string;
  org_unit: string | null;
  source: string;
  source_ref: string | null;
  entry_date: string;
  kind: "actual" | "committed";
  amount_cents: number;
  currency: string;
  amount_base_cents: number;
  fx_rate: number;
  capitalizable: boolean;
  description: string;
  supplier: string | null;
  member: string | null;
  hours: number | null;
  hourly_cents: number | null;
  import_run_id: string | null;
  created_at: string;
  /** Di una fattura: l'ordine che salda. */
  order_id: string | null;
  order_ref: string | null;
  order_supplier: string | null;
  /** Di un ordine: chiuso, già fatturato, ancora da fatturare. */
  order_closed: boolean;
  invoiced_base_cents: number;
  open_base_cents: number;
};
/** I soldi di un lavoro (richiesta e progetto insieme) in un esercizio. */
export type WorkMoney = {
  element_id: string;
  element_key: string;
  element_title: string;
  restricted?: boolean;
  is_project: boolean;
  /** La richiesta (o il progetto) su cui si chiede il budget. */
  budget_key: string;
  /** 0 = nessuna stima. */
  estimate_low_cents: number;
  estimate_high_cents: number;
  approved_cents: number;
  /** Tornato libero alla fine del lavoro: non è più nell'approvato. */
  returned_cents: number;
  pending_cents: number;
  ordered_cents: number;
  spent_cents: number;
  /** Negativo se il lavoro è oltre il suo budget. */
  left_cents: number;
  areas: string;
};
export type YearMoney = {
  fiscal_year_id: string;
  fiscal_year: string;
  currency: string;
  envelope_cents: number | null;
  spent_cents: number;
  ordered_cents: number;
  to_spend_cents: number;
  pending_cents: number;
  free_cents: number | null;
  works: WorkMoney[];
};
export type CostPage = {
  items: CostEntry[];
  next?: string;
  total_base_cents: number;
  count: number;
  actual_base_cents: number;
  committed_base_cents: number;
};
export type CostFilter = {
  element?: string;
  category?: string;
  kind?: string;
  source?: string;
  from?: string;
  to?: string;
  q?: string;
  /** Ordini con qualcosa da fatturare, o spese senza ordine. */
  view?: "open_orders" | "no_order";
  /** Le fatture di questi ordini (id separati da virgola). */
  orders?: string;
  /** Voci per pagina (al massimo 200). */
  limit?: number;
};
export type CostInput = {
  /** Con un ordine non servono: il lavoro e la categoria sono i suoi. */
  element?: string;
  cost_category_id?: string;
  order_id?: string | null;
  source?: string;
  source_ref?: string | null;
  entry_date: string;
  kind?: string;
  amount_cents: number;
  currency?: string;
  capitalizable?: boolean;
  description?: string;
  supplier?: string | null;
};
export type Rate = {
  id: string;
  member_id: string | null;
  member: string | null;
  role_key: string | null;
  hourly_cents: number;
  currency: string;
  valid_from: string;
  valid_to: string | null;
  note: string;
  uses: number;
};
export type RateInput = {
  member_id?: string | null;
  role_key?: string | null;
  hourly_cents: number;
  currency?: string;
  valid_from: string;
  valid_to?: string | null;
  note?: string;
};
export type WorkLog = {
  id: string;
  element_id: string;
  element_key: string;
  /** Riguarda un elemento riservato che chi guarda non vede: chiave, titolo e testi arrivano vuoti, gli importi no. */
  restricted?: boolean;
  member_id: string;
  member: string;
  work_date: string;
  hours: number;
  role_key: string | null;
  capitalizable: boolean;
  text: string | null;
  cost_base_cents: number | null;
  rate_kind: "member" | "role" | null;
  hourly_cents: number | null;
  rate_currency: string | null;
  fx_rate: number | null;
};
export type WorkLogInput = {
  element: string;
  member_id?: string;
  work_date: string;
  hours: number;
  role_key?: string | null;
  capitalizable?: boolean;
  text?: string | null;
};
export type ExchangeRate = { currency: string; valid_on: string; rate_to_base: number };

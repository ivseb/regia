// Budget e costi: /finance per chi ha finance.read, totali
// aggregati della richiesta per tutti quelli che la vedono.

export type FinSettings = {
  base_currency: string;
  labor_category_id: string | null;
  portfolio_fiscal_year_id: string | null;
  portfolio_basis: "envelope" | "residual";
  alert_thresholds: number[];
};
export type FiscalYear = {
  id: string;
  name: string;
  start_date: string;
  end_date: string;
  status: "planning" | "open" | "closed";
  envelope_cents: number | null;
  allocated_cents: number;
  requested_cents: number;
  residual_cents: number | null;
  budgets: number;
};
export type CostCategory = {
  id: string;
  name: string;
  code: string | null;
  parent_id: string | null;
  nature: "capex" | "opex";
  sourcing: "internal" | "external";
  active: boolean;
};
export type FundingSource = { id: string; name: string; code: string | null; active: boolean };
export type FinOverview = {
  settings: FinSettings;
  fiscal_years: FiscalYear[];
  categories: CostCategory[];
  funding_sources: FundingSource[];
  import_fields: Record<string, string>;
  can_write: boolean;
};
export type BudgetLine = {
  id: string;
  cost_category_id: string;
  category: string;
  nature: string;
  org_unit_id: string | null;
  org_unit: string | null;
  funding_source_id: string | null;
  funding_source: string | null;
  period: string | null;
  amount_cents: number;
  effective_cents: number;
  pending_out_cents: number;
  note: string | null;
  /** Quanto costa la voce negli anni dopo quello del budget: `offset` 1 è il primo. */
  later: LaterAmount[];
};
export type LaterAmount = { offset: number; amount_cents: number };
export type BudgetKind = "requested" | "revised" | "forecast";
/** Finché la campagna è aperta le richieste dell'anno si confrontano: il budget resta in bozza. */
export type BudgetWaiting = {
  campaign_id: string;
  campaign: string;
  /** La gara è solo per i soldi di questo fondo; vuoto: per tutti i budget dell'anno. */
  fund_id: string;
  /** Quanto chiedono le altre richieste in gara per gli stessi soldi. */
  others_cents: number;
  /** La campagna è chiusa e si decide per tutte le sue richieste insieme. */
  in_approval?: boolean;
};
/** Che cosa ha deciso la campagna chiusa dell'anno per una richiesta. */
export type BudgetDecided = {
  campaign_id: string;
  campaign: string;
  /** I soldi in gara erano di questo fondo; vuoto: di tutto il budget dell'anno. */
  fund_id: string;
  /** Falso: la richiesta è rimasta fuori e gli importi sono zero. */
  inside: boolean;
  amount_cents: number;
  later_cents: number;
  asked_cents: number;
  /** Che cosa resta fuori, o perché non ora. */
  note: string;
  /** La campagna è stata approvata tutta insieme: fino agli importi decisi non serve un'altra firma. */
  approved?: boolean;
};
export type Budget = {
  id: string;
  element_id: string;
  element_key: string;
  element_title: string;
  /** Riguarda un elemento riservato che chi guarda non vede: chiave, titolo e testi arrivano vuoti, gli importi no. */
  restricted?: boolean;
  fiscal_year_id: string;
  fiscal_year: string;
  kind: BudgetKind;
  version: number;
  status: "draft" | "submitted" | "approved" | "superseded" | "released";
  note: string;
  decision_note: string | null;
  based_on_id: string | null;
  total_cents: number;
  /** Negli anni dopo: si approva insieme, ma resta promesso finché Finanza non lo conferma. */
  later_cents: number;
  /** I nomi degli anni dopo, dal primo; solo leggendo un budget con le sue voci. */
  later_years?: string[];
  /** Il fondo o l'area che paga; solo leggendo un budget con le sue voci. */
  payer?: string;
  effective_cents: number;
  /** Tornato libero alla fine del lavoro: non è più nell'approvato. */
  returned_cents: number;
  approval_request_id: string | null;
  approval_status: string | null;
  /** Come si è chiusa l'ultima approvazione di una bozza. */
  last_outcome?: "rejected" | "deferred" | "withdrawn" | null;
  approved_by: string | null;
  approved_at: string | null;
  submitted_at: string | null;
  created_at: string;
  lines?: BudgetLine[];
  can_edit: boolean;
  pending_transfers: boolean;
  /** Nodo dell'albero dei budget da cui attinge (null = nessuno). */
  allocation_id?: string | null;
  /** Il nodo è stato proposto dall'unità richiedente, non scelto a mano. */
  allocation_auto?: boolean;
  waiting?: BudgetWaiting;
  /** L'importo presentato, se l'ultima firma lo ha ridotto. */
  presented_cents?: number | null;
  /** L'importo più basso indicato da chi sta per dare l'ultima firma. */
  approved_target_cents?: number | null;
  /** Perché si approva meno del presentato. */
  reduction_reason?: string | null;
};
export type LineInput = {
  cost_category_id: string;
  org_unit_id?: string | null;
  funding_source_id?: string | null;
  period?: string | null;
  amount_cents: number;
  note?: string | null;
};
export type Transfer = {
  id: string;
  from_line_id: string;
  to_line_id: string;
  from_element: string;
  to_element: string;
  /** Budget di un elemento riservato che chi guarda non vede. */
  from_restricted?: boolean;
  to_restricted?: boolean;
  from_category: string;
  to_category: string;
  fiscal_year: string;
  amount_cents: number;
  reason: string;
  status: "pending" | "approved" | "rejected";
  approval_request_id: string | null;
  created_by: string | null;
  created_at: string;
  decided_by: string | null;
  decided_at: string | null;
  decision_note: string | null;
};
/** Speso e impegnato oltre il budget approvato di una richiesta o di un progetto. */
export type BudgetOverrun = {
  element_id: string;
  element_key: string;
  element_title: string;
  currency: string;
  approved_cents: number;
  exposure_cents: number;
  over_cents: number;
  restricted?: boolean;
};

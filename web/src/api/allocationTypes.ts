import { type BudgetKind } from "./financeTypes";
import { type ApprovalRequest } from "./elementTypes";

export type BudgetGranularity = "year" | "semester" | "quarter" | "month";
export type EndPolicy = "return" | "carry" | "lapse";
export type BudgetSettings = {
  period_granularity: BudgetGranularity;
  end_policy: EndPolicy;
  /** null = nessuna soglia: gli spostamenti della finanza valgono subito, per qualunque importo. */
  transfer_threshold_cents: number | null;
  transfer_body_kind: "investment_committee" | "steering" | "architecture_board" | "cab" | "other" | "finance";
  free_allocation: boolean;
  warn_days: number;
};
export type BudgetSettingsInput = Partial<Omit<BudgetSettings, "transfer_threshold_cents">> & {
  transfer_threshold_cents?: number;
  clear_threshold?: boolean;
};

export type PeriodStatus = "planning" | "open" | "closing" | "closed";
export type BudgetPeriod = {
  id: string;
  fiscal_year_id: string;
  fiscal_year: string;
  name: string;
  ordinal: number;
  start_date: string;
  end_date: string;
  status: PeriodStatus;
  closed_at: string | null;
  /** Giorni alla fine; null se il periodo è chiuso o già finito. */
  days_to_close: number | null;
  /** Id della radice (il plafond del periodo): solo la finanza la vede. */
  root_id: string | null;
};

export type AllocationNumbers = {
  allocated_cents: number;
  distributed_cents: number;
  reserve_cents: number;
  /** Budget approvati; `committed_cents` conta in più le spese che nessun budget copre. */
  approved_cents: number;
  committed_cents: number;
  orders_cents: number;
  spent_cents: number;
  residual_cents: number;
  forecast_cents: number;
  /** Budget mandati in approvazione e non ancora decisi. */
  pending_cents: number;
  /** Già promessi per questo periodo a lavori degli anni prima, da confermare. */
  promised_cents: number;
};
export type AllocationNode = AllocationNumbers & {
  id: string;
  period_id: string;
  parent_id: string | null;
  kind: "root" | "unit" | "fund" | "element";
  org_unit_id: string | null;
  fund_id: string | null;
  element_id: string | null;
  label: string;
  unit_code: string | null;
  manager_name: string | null;
  nature: "capex" | "opex" | null;
  funding_source_id: string | null;
  cost_category_id: string | null;
  end_policy: EndPolicy | null;
  note: string;
  archived: boolean;
  depth: number;
  children: number;
  can_allocate: boolean;
  can_edit: boolean;
  /** Stanziamento di una richiesta riservata che chi guarda non vede. */
  restricted?: boolean;
  budgets?: NodeBudget[];
};
/** Budget di progetto che attinge da un nodo: `committed_cents` è il totale se approvato (non previsione), altrimenti 0. */
export type NodeBudget = {
  id: string;
  kind: BudgetKind;
  version: number;
  status: string;
  total_cents: number;
  element_key: string;
  element_title: string;
  /** Riguarda un elemento riservato che chi guarda non vede: chiave, titolo e testi arrivano vuoti, gli importi no. */
  restricted?: boolean;
  committed_cents: number;
};
/** Un budget approvato che nessuna area paga ancora. */
export type UnassignedBudget = {
  id: string;
  kind: BudgetKind;
  version: number;
  element_key: string;
  element_title: string;
  restricted?: boolean;
  total_cents: number;
};
export type BudgetTree = {
  periods: BudgetPeriod[];
  period_id?: string;
  items: AllocationNode[];
  /** I totali dell'esercizio: solo per chi legge la finanza. */
  year?: { unassigned_cents: number; unassigned: UnassignedBudget[] } | null;
};
/** L'importo di un'area o di un fondo: lo stanziamento se c'è già, altrimenti l'unità o il fondo. */
export type AreaAmountInput = {
  fund_id?: string;
  allocation_id: string;
  org_unit_id: string;
  amount_cents: number;
  nature: "" | "capex" | "opex";
};
export type AreasResult = { period: BudgetPeriod; notified: string[]; without_manager: string[] };
export type AllocationMovement = {
  id: string;
  kind: "initial" | "allocate" | "transfer" | "return" | "carry" | "lapse" | "adjust";
  /** Con segno: effetto sullo stanziato del nodo. */
  amount_cents: number;
  counterpart_id: string | null;
  counterpart: string | null;
  batch_id: string;
  closure_id: string | null;
  transfer_id: string | null;
  approval_request_id: string | null;
  reason: string;
  created_by: string | null;
  created_at: string;
  /** Stanziato del nodo dopo il movimento. */
  balance_cents: number;
};

export type ClosureLine = {
  allocation_id: string;
  label: string;
  depth: number;
  kind: "root" | "unit" | "element";
  policy: EndPolicy;
  policy_source: "tenant" | "node";
  allocated_cents: number;
  committed_cents: number;
  remainder_cents: number;
  return_cents: number;
  carry_cents: number;
  lapse_cents: number;
  /** Ordini ancora da fatturare e soldi oltre il budget: la chiusura non li tocca. */
  open_orders_cents: number;
  over_cents: number;
};
export type ClosurePreview = {
  period_id: string;
  next_period_id: string | null;
  next_period: string | null;
  default_policy: EndPolicy;
  lines: ClosureLine[];
  return_cents: number;
  carry_cents: number;
  lapse_cents: number;
  open_commitments: number;
  /** Ci sono soldi da passare al periodo dopo, ma il periodo dopo non c'è. */
  next_period_missing: boolean;
  /** C'è un riporto: la conferma richiede approve_carry. */
  needs_approval: boolean;
  can_confirm: boolean;
  /** Le decisioni sui soldi del periodo che la chiusura lascia a metà. */
  open_decisions: OpenDecision[];
};
/** Budget o spostamento in approvazione, o promessa di un anno prima da confermare. */
export type OpenDecision = {
  kind: "budget" | "transfer" | "promise";
  work: string;
  /** L'area o il fondo che paga; `towards` chi riceve, per gli spostamenti. */
  place: string;
  towards: string;
  amount_cents: number;
};
export type PeriodClosure = {
  id: string;
  period_id: string;
  next_period_id: string | null;
  status: "confirmed" | "undone";
  return_cents: number;
  carry_cents: number;
  lapse_cents: number;
  created_at: string;
  undone_at: string | null;
  /** Il codice del motivo per cui non si annulla più; vuoto se si può. */
  undo_blocked: "" | "validation.finance.next_period_closed" | "validation.finance.next_period_has_allocations";
};

export type AllocationTransfer = {
  id: string;
  period_id: string;
  from_allocation_id: string;
  to_allocation_id: string;
  from: string;
  to: string;
  amount_cents: number;
  reason: string;
  status: "pending" | "approved" | "rejected" | "cancelled";
  approval_kind: "none" | "manager" | "body";
  approver_member_id: string | null;
  approval_request_id: string | null;
  /** L'elemento su cui si decide l'approvazione, se sposta soldi da o verso una richiesta o un progetto. */
  approval_element: string | null;
  /** Tra due aree, in attesa: chi decide e cosa può fare chi guarda (si decide nel budget per area). */
  approval?: ApprovalRequest & { can_withdraw?: boolean; can_remind?: boolean };
  created_by: string | null;
  created_at: string;
  decided_at: string | null;
  decision_note: string | null;
};
export type ElementAllocation = {
  id: string;
  period_id: string;
  period: string;
  allocated_cents: number;
  fiscal_year: string;
  fiscal_year_id: string;
  period_status: PeriodStatus;
  start_date: string;
  end_date: string;
  /** Nodi sopra, dalla radice, tra quelli che chi chiama vede. */
  path: string[];
  others_cents: number;
  /** Stanziato meno ciò che impegnano gli altri budget approvati (può essere negativo). */
  available_cents: number;
  /** Totale del budget indicato nel periodo del nodo (0 senza budget). */
  mine_cents: number;
  linked: boolean;
  /** «element»: il nodo del progetto; «unit»: il nodo di un'unità (proposto dall'unità richiedente). */
  kind: "element" | "unit";
  /** Nome dell'unità, per i nodi di unità. */
  label: string;
  /** Quanto del nodo è già dato ai nodi sotto (non resta ai budget diretti). */
  distributed_cents: number;
  /** È il nodo che si propone: l'unità richiedente, o la prima sopra di lei che ne ha uno. */
  proposed: boolean;
};
export type ElementAllocations = {
  items: ElementAllocation[];
  linked_id: string | null;
  linked_hidden: boolean;
  /** Perché non c'è un nodo proposto: la richiesta non ha unità, nessun nodo adatto, o il nodo non ha abbastanza residuo. */
  auto_reason: "" | "no_unit" | "no_node" | "no_room";
  /** Il nodo collegato è stato proposto dall'unità richiedente. */
  auto: boolean;
};

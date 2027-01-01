export type RankScope = {
  unit_id: string;
  unit: string;
  period_id?: string;
  period?: string;
  allocation_id?: string;
  allocated_cents: number;
  residual_cents: number;
  /** Di quanto l'area è oltre il suo budget (allora residual_cents è zero). */
  over_cents: number;
  /** La parte del residuo già chiesta da budget che aspettano una firma. */
  pending_cents: number;
  has_allocation: boolean;
};

/** I soldi di un'area nel periodo: free_cents è negativo se è oltre il suo budget. */
export type AreaMoneyRow = {
  id: string;
  parent_id: string | null;
  unit_id: string;
  label: string;
  allocated_cents: number;
  approved_cents: number;
  pending_cents: number;
  free_cents: number;
};
export type AreasMoney = {
  /** I periodi in cui almeno un'area ha un budget. */
  periods: { id: string; name: string; fiscal_year: string }[];
  period_id: string;
  currency: string;
  items: AreaMoneyRow[];
  /** La parte del budget che nessuna area ha ricevuto. */
  unassigned: { allocated_cents: number; free_cents: number } | null;
};

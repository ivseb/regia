import { type BudgetKind } from "./financeTypes";

export type FinTotals = {
  currency: string;
  estimate_low_cents: number | null;
  estimate_high_cents: number | null;
  estimate_currency: string;
  approved_cents: number | null;
  /** Tornato libero alla fine del lavoro: non è più nell'approvato. */
  returned_cents: number;
  pending_cents: number | null;
  actual_cents: number;
  committed_cents: number;
  capex_actual_cents: number;
  forecast_cents: number | null;
  forecast_source: "forecast" | "eac" | null;
  consumption_pct: number | null;
  /** (consuntivo + impegnato) sul budget approvato, in %; overrun_cents: di quanto insieme lo superano. */
  exposure_pct: number | null;
  overrun_cents: number | null;
  alert_thresholds: number[];
  by_category: {
    cost_category_id: string;
    category: string;
    nature: string;
    budget_cents: number;
    actual_cents: number;
    committed_cents: number;
  }[];
  by_month: { month: string; actual_cents: number; committed_cents: number }[];
  budgets: {
    id: string;
    fiscal_year: string;
    kind: BudgetKind;
    version: number;
    status: string;
    total_cents: number;
  }[];
  ev_enabled: boolean;
  can_see_details: boolean;
  can_edit: boolean;
};
export type EVSnapshot = {
  period_end: string;
  bac_cents: number;
  pv_cents: number;
  ev_cents: number;
  ac_cents: number;
  percent_complete: number;
  cpi: number | null;
  spi: number | null;
  eac_cents: number | null;
  vac_cents: number | null;
  manual: boolean;
  computed_at: string;
};
export type EVProject = {
  element_id: string;
  key: string;
  title: string;
  ev_enabled: boolean;
  ev_method: "percent_complete" | "milestones" | "work_packages" | null;
  percent_complete: number;
  baseline_budget_id: string | null;
  bac_cents: number;
  plan_start: string | null;
  plan_end: string | null;
  latest: EVSnapshot | null;
  snapshots?: EVSnapshot[];
  curve?: { date: string; pv_cents: number }[];
  can_edit: boolean;
};

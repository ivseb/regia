import { call, queryString, q } from "../http";
import {
  type BudgetSettings,
  type BudgetSettingsInput,
  type BudgetPeriod,
  type BudgetGranularity,
  type AreaAmountInput,
  type AreasResult,
  type AllocationTransfer,
  type ClosurePreview,
  type PeriodClosure,
  type BudgetTree,
  type AllocationNode,
  type EndPolicy,
  type AllocationMovement,
  type ElementAllocations,
} from "./allocationTypes";
import { type Budget, type FinOverview } from "./financeTypes";

export const budgetApi = {
  settings: () => call<BudgetSettings>("GET", "/budget/settings"),
  saveSettings: (s: BudgetSettingsInput) => call<BudgetSettings>("PUT", "/budget/settings", s),
  periods: (fiscal_year_id?: string) =>
    call<{ items: BudgetPeriod[] }>("GET", `/budget/periods${queryString({ fiscal_year_id })}`),
  generatePeriods: (fiscal_year_id: string, granularity?: BudgetGranularity) =>
    call<{ items: BudgetPeriod[] }>(
      "POST",
      `/budget/fiscal-years/${q(fiscal_year_id)}/periods`,
      granularity ? { granularity } : undefined,
    ),
  /** Budget dell'anno e importi delle aree insieme; `assign` apre il periodo e avvisa chi guida le aree. */
  /** `redivide`: rifà la divisione di un anno assegnato che nessuno ha ancora usato, senza la soglia degli spostamenti. */
  saveAreas: (
    period_id: string,
    a: { envelope_cents?: number; areas: AreaAmountInput[]; assign?: boolean; redivide?: boolean },
  ) => call<AreasResult>("PUT", `/budget/periods/${q(period_id)}/areas`, a),
  /** Altri soldi per un'area, a chi sta sopra: valgono dopo il suo sì. */
  askMoney: (allocation_id: string, amount_cents: number, reason: string) =>
    call<AllocationTransfer>("POST", `/budget/allocations/${q(allocation_id)}/ask`, { amount_cents, reason }),
  closePreview: (period_id: string) => call<ClosurePreview>("GET", `/budget/periods/${q(period_id)}/close-preview`),
  startClosing: (period_id: string) => call<BudgetPeriod>("POST", `/budget/periods/${q(period_id)}/start-closing`),
  closePeriod: (period_id: string, approve_carry = false) =>
    call<PeriodClosure>("POST", `/budget/periods/${q(period_id)}/close`, { approve_carry }),
  undoClose: (period_id: string) => call<BudgetPeriod>("POST", `/budget/periods/${q(period_id)}/undo-close`),
  closures: (period_id: string) => call<{ items: PeriodClosure[] }>("GET", `/budget/periods/${q(period_id)}/closures`),

  tree: (period_id?: string) => call<BudgetTree>("GET", `/budget/tree${queryString({ period_id })}`),
  node: (id: string) => call<AllocationNode>("GET", `/budget/allocations/${q(id)}`),
  patchNode: (
    id: string,
    p: { end_policy?: EndPolicy | ""; note?: string; archived?: boolean; cost_category_id?: string },
  ) => call<AllocationNode>("PATCH", `/budget/allocations/${q(id)}`, p),
  movements: (id: string) => call<{ items: AllocationMovement[] }>("GET", `/budget/allocations/${q(id)}/movements`),

  transfers: (period_id?: string) =>
    call<{ items: AllocationTransfer[] }>("GET", `/budget/transfers${queryString({ period_id })}`),
  requestTransfer: (t: {
    from_allocation_id: string;
    to_allocation_id?: string;
    /** Al posto di `to_allocation_id`: un fondo che in questo periodo non ha ancora soldi. */
    to_fund_id?: string;
    amount_cents: number;
    /** Obbligatorio solo se qualcuno deve decidere. */
    reason?: string;
  }) => call<AllocationTransfer>("POST", "/budget/transfers", t),
  /** Nodi compatibili: per un elemento (id o chiave) e un esercizio, oppure per un budget (`budget_id`). */
  elementAllocations: (f: { element_id?: string; fiscal_year_id?: string; budget_id?: string }) =>
    call<ElementAllocations>("GET", `/budget/element-allocations${queryString(f)}`),
  /** Collega (o scollega con null) un budget di progetto a uno stanziamento: serve finance.write. */
  linkBudget: (budget_id: string, allocation_id: string | null) =>
    call<Budget & { allocation_id: string | null }>("PUT", `/finance/budgets/${q(budget_id)}/allocation`, {
      allocation_id,
    }),
};

/** Risposta di GET /finance/overview con le aggiunte del budget gerarchico. */
export type FinOverviewBudget = FinOverview & { budget_settings: BudgetSettings; periods: BudgetPeriod[] };
/** Budget di progetto con il collegamento allo stanziamento (campo presente in tutte le risposte dei budget). */
export type BudgetLinked = Budget & { allocation_id: string | null };

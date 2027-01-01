// Il budget che si può leggere in virtù del singolo passo di firma.
import { call, q } from "../http";
import type { Budget, BudgetDecided } from "./financeTypes";
import type { SigningBasis } from "./signingBasis";

export type BudgetReview = {
  /** Chi guarda decide l'ultimo passo e può indicare un importo approvato più basso. */
  can_set_amount?: boolean;
  budget: Budget;
  previous: Budget | null;
  decided: BudgetDecided | null;
  /** Solo finché il budget aspetta una firma. */
  basis: SigningBasis | null;
  changes: { category: string; before_cents: number; after_cents: number }[];
};

export const budgetOfStep = (stepId: string) => call<BudgetReview>("GET", `/approvals/steps/${q(stepId)}/budget`);

export const setApprovedAmount = (stepId: string, cents: number | null, reason: string) =>
  call<{ presented_cents: number; approved_cents: number | null }>(
    "PUT",
    `/approvals/steps/${q(stepId)}/approved-amount`,
    { approved_cents: cents, reason },
  );

// Traduzione inglese di it/summary-budget-estimate.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/summary-budget-estimate";

export default {
  "summary.action.estimate_over": "The estimate is {amount} above the approved amount: a new approval is needed",
  "summary.action.estimate_over_budget":
    "The estimate is {amount} above the approved budget: check that the work has been reduced",
  "summary.action.budget_unapproved": "Budget not approved",
} satisfies Translation<typeof it>;

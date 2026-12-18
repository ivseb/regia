// Traduzione inglese di it/budget-caps.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/budget-caps";

export default {
  "budget.tetti.pending": "Pending approval from others",
  "budget.tetti.pendingExceeds":
    "With the budgets already pending approval, the area would go over its allocation by {amount}: if they are approved first, this one will be rejected.",
  "budget.tetti.outcome.rejected": "rejected",
  "budget.tetti.outcome.deferred": "deferred",
  "budget.tetti.outcome.withdrawn": "withdrawn",
  "budget.tetti.noThreshold":
    "No threshold configured and no manager above the two areas: the transfer takes effect immediately.",
} satisfies Translation<typeof it>;

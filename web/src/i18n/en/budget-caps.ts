// Traduzione inglese di it/budget-caps.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/budget-caps";

export default {
  "budget.tetti.pending": "Pending approval from others",
  "budget.tetti.pendingExceeds":
    "Other budgets are waiting for approval on the same money: if they go first, this one is {amount} short.",
  "budget.tetti.outcome.rejected": "rejected",
  "budget.tetti.outcome.deferred": "deferred",
  "budget.tetti.outcome.withdrawn": "withdrawn",
} satisfies Translation<typeof it>;

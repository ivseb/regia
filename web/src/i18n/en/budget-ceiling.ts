// Traduzione inglese di it/budget-ceiling.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/budget-ceiling";

export default {
  "budget.plafond.note.rejected": "Rejected:",
  "budget.plafond.note.deferred": "Deferred:",
  "budget.plafond.note.withdrawn": "Withdrawn:",

  "budget.plafond.costDelete.ask": "Delete this entry?",
  "budget.plafond.costDelete.yes": "Yes, delete",

  "budget.plafond.areaApproved": "Budget already approved: {residual} left in the area",
  "budget.plafond.areaInside": "Inside the budget: asks for {requested}, {residual} still available in the area",
  "budget.plafond.areaOutside":
    "Below the cut line: requests worth {before} come before this one, {residual} left in the area",
} satisfies Translation<typeof it>;

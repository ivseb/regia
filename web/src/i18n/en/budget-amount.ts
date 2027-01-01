// Traduzione inglese di it/budget-amount.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/budget-amount";

export default {
  "budget.importo.label": "Approved amount (optional)",
  "budget.importo.help":
    "If you approve less than was submitted, enter the total here: the lines are reduced in proportion and whoever prepared the budget is told. Empty = the submitted amount is approved.",
  "budget.importo.save": "Set the amount",
  "budget.importo.clear": "Approve the submitted amount",
  "budget.importo.set":
    "{approved} will be approved instead of {presented}. The amount applies with your approval decision.",
  "budget.importo.same": "The submitted amount will be approved: {presented}.",
  "budget.importo.tooHigh": "The approved amount cannot exceed the submitted one ({presented}).",
  "budget.importo.invalid": "Enter a valid amount.",
  "budget.importo.reason": "Why less than asked",
  "budget.importo.reasonMissing":
    "Write why you approve less: whoever asked for the work and whoever leads it will read it.",
  "budget.importo.reduced": "Submitted {presented}, approved {approved}",
} satisfies Translation<typeof it>;

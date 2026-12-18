// Traduzione inglese di it/budgetDecision.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/budgetDecision";

export default {
  "budgetDecision.show": "See the budget lines",
  "budgetDecision.hide": "Hide the budget lines",
  "budgetDecision.caption": "Budget lines, version {version}",
  "budgetDecision.category": "Item",
  "budgetDecision.period": "Month",
  "budgetDecision.amount": "Amount",
  "budgetDecision.total": "Total",
  "budgetDecision.vsPrevious": "Compared to version {version}: from {before} to {after}",
  "budgetDecision.change": "{category}: from {before} to {after}",
  "budgetDecision.noChanges": "The items are the same as in the previous version.",
  "budgetDecision.first": "This is the first budget version of this request for the fiscal year.",
  "budgetDecision.note": "Note from whoever prepared it: {note}",
} satisfies Translation<typeof it>;

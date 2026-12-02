// Le righe del budget per chi lo decide (verifica di usabilità, G6): BudgetInDecisione.tsx.
import type { Translation } from "../types";
import type it from "../it/budgetDecisione";

export default {
  "budgetDecisione.show": "See the budget lines",
  "budgetDecisione.hide": "Hide the budget lines",
  "budgetDecisione.caption": "Budget lines, version {version}",
  "budgetDecisione.category": "Item",
  "budgetDecisione.period": "Month",
  "budgetDecisione.amount": "Amount",
  "budgetDecisione.total": "Total",
  "budgetDecisione.vsPrevious": "Compared to version {version}: from {before} to {after}",
  "budgetDecisione.change": "{category}: from {before} to {after}",
  "budgetDecisione.noChanges": "The items are the same as in the previous version.",
  "budgetDecisione.first": "This is the first budget version of this request for the fiscal year.",
  "budgetDecisione.note": "Note from whoever prepared it: {note}",
} satisfies Translation<typeof it>;

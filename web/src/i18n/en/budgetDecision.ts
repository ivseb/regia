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
  "budgetDecision.fromTo": "The budget goes from {before} to {after}.",
  "budgetDecision.more": "{amount} more.",
  "budgetDecision.why": "Why: {note}",
  "budgetDecision.spent": "{spent} already spent.",
  "budgetDecision.spentOrdered": "{spent} already spent and {ordered} ordered.",
  "budgetDecision.otherEstimate": "{who} proposes another estimate: {amount}",
  "budgetDecision.notEnough": "{who} says this money isn't enough: the estimate is still {amount}",
  "budgetDecision.declined": "{who} kept the previous estimate: “{reason}”",
  "budgetDecision.payerHas": "“{payer}” has the money: {free} available, {need} needed here.",
  "budgetDecision.payerCrowded": "Other budgets waiting ask for {amount}: they don't all fit.",
  "budgetDecision.payerShort": "“{payer}” is short of {amount}: the budget can't be approved until it has it.",
  "budgetDecision.note": "Note from whoever prepared it: {note}",
} satisfies Translation<typeof it>;

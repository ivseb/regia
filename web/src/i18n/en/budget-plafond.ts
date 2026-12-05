// Fiscal-year ceiling totals, budgets without an area, consistent request/area sentences, confirmations: keys «budget.plafond.».
import type { Translation } from "../types";
import type it from "../it/budget-plafond";

export default {
  "budget.plafond.note.rejected": "Rejected:",
  "budget.plafond.note.deferred": "Deferred:",
  "budget.plafond.note.withdrawn": "Withdrawn:",

  "budget.plafond.costDelete.ask": "Delete this entry?",
  "budget.plafond.costDelete.yes": "Yes, delete",

  "budget.plafond.areaApproved": "Budget already approved: {residual} left in the area",
  "budget.plafond.areaInside": "Inside the budget: asks for {requested}, {residual} still available in the area",
  "budget.plafond.areaOutside": "Below the cut line: requests worth {before} come before this one, {residual} left in the area",

  "budget.plafond.year.label": "Fiscal-year ceiling",
  "budget.plafond.year.envelope": "Ceiling",
  "budget.plafond.year.approved": "Approved (all budgets)",
  "budget.plafond.year.residual": "Remaining",
  "budget.plafond.unassigned.title": "Approved budgets without an area: {amount} ({count})",
  "budget.plafond.unassigned.help": "They count against the ceiling but sit in no node of the tree. Assign an area to each so the per-area totals match the fiscal-year ones.",
  "budget.plafond.unassigned.assign": "Assign the area",
  "budget.plafond.closedPeriodCost": "Entry saved: its date falls in {period}, which is already closed. Closing does not touch costs, but that period's totals were already carried over: check the date is right.",
  "budget.plafond.closedNote": "Period closed on {date}: to distribute or transfer, reopen the period.",
} satisfies Translation<typeof it>;

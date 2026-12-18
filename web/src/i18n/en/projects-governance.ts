// Traduzione inglese di it/projects-governance.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/projects-governance";

export default {
  "projects.governo.cr.proposedEnd": "New deadline (optional)",
  "projects.governo.cr.proposedBudget": "New budget (optional)",
  "projects.governo.cr.budgetHelp":
    "The amount in euros. It is only declared here: the budget changes with a revision in Finance.",
  "projects.governo.cr.endHelp": "If the change request is approved, this becomes the project deadline.",
  "projects.governo.cr.deadline": "Deadline: from {from} to {to}",
  "projects.governo.cr.deadlineNew": "Deadline: to {to}",
  "projects.governo.cr.budget": "Budget: from {from} to {to}",
  "projects.governo.cr.budgetNew": "Budget: to {to}",
  "projects.governo.cr.budgetViaFinance": "The budget is updated with a revision in Finance.",
  "projects.governo.cr.deadlineApplied": "Approved: the project deadline is now the new one.",
  "projects.governo.cr.reason": "Reason",
  "projects.governo.cr.openTitle": "Change requests to decide",
  "projects.governo.cr.noReason": "No reason written.",

  "projects.governo.dates.start": "Start",
  "projects.governo.dates.end": "End",
  "projects.governo.dates.save": "Save the dates",
  "projects.governo.dates.help": "You can type past dates too. Items that depend on this one move accordingly.",
  "projects.governo.dates.both": "Enter both the start and the end.",
  "projects.governo.dates.order": "The end is before the start.",

  "projects.governo.confirm.cancel": "Cancel",
  "projects.governo.autoPlan.question": {
    one: "I will give dates to 1 item: it starts today and lasts 5 days, respecting dependencies. Items that already have dates do not change.",
    other:
      "I will give dates to {count} items: they start today and last 5 days each, respecting dependencies. Items that already have dates do not change.",
  },
  "projects.governo.autoPlan.go": "Yes, plan them",
  "projects.governo.baseline.question":
    "Set the baseline? Today's plan becomes the reference and cannot be changed: dates and estimates change only with an approved change request.",
  "projects.governo.baseline.go": "Yes, set the baseline",
  "projects.governo.report.question": "Send the status report? Once sent it cannot be edited.",
  "projects.governo.report.go": "Yes, send",

  "projects.overview.reason.spend_ahead": "The budget spent is well ahead of the work done",
  "projects.governo.reason.pastTargetNoPlan":
    "The deadline has already passed and the plan has no dates: {days} working days late",
  "projects.governo.reason.spendAhead": "{spent}% of the budget is spent with {done}% of the work done",
} satisfies Translation<typeof it>;

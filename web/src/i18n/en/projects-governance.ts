// Traduzione inglese di it/projects-governance.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/projects-governance";

export default {
  "projects.governance.cr.proposedEnd": "New deadline (optional)",
  "projects.governance.cr.proposedBudget": "New budget (optional)",
  "projects.governance.cr.budgetHelp":
    "What the project costs in all, over all its years. Today it has {amount}. Whoever signs the new budget also approves the change request: one signature is enough.",
  "projects.governance.cr.noBudget": "The project has no approved budget yet: here the amount is only declared.",
  "projects.governance.cr.oneSignature": "Whoever signs the new budget also approves the change request.",
  "projects.governance.cr.endHelp": "If the change request is approved, this becomes the project deadline.",
  "projects.governance.cr.deadline": "Deadline: from {from} to {to}",
  "projects.governance.cr.deadlineNew": "Deadline: to {to}",
  "projects.governance.cr.budget": "Budget: from {from} to {to}",
  "projects.governance.cr.budgetNew": "Budget: to {to}",
  "projects.governance.cr.deadlineApplied": "Approved: the project deadline is now the new one.",
  "projects.governance.cr.reason": "Reason",
  "projects.governance.cr.openTitle": "Change requests to decide",
  "projects.governance.cr.noReason": "No reason written.",

  "projects.governance.dates.start": "Start",
  "projects.governance.dates.end": "End",
  "projects.governance.dates.save": "Save the dates",
  "projects.governance.dates.help": "You can type past dates too. Items that depend on this one move accordingly.",
  "projects.governance.dates.both": "Enter both the start and the end.",
  "projects.governance.dates.order": "The end is before the start.",

  "projects.governance.confirm.cancel": "Cancel",
  "projects.governance.autoPlan.question": {
    one: "I will give dates to 1 item: it starts today and lasts 5 days, respecting dependencies. Items that already have dates do not change.",
    other:
      "I will give dates to {count} items: they start today and last 5 days each, respecting dependencies. Items that already have dates do not change.",
  },
  "projects.governance.autoPlan.go": "Yes, plan them",
  "projects.governance.baseline.question":
    "Set the baseline? Today's plan becomes the reference and cannot be changed: dates and estimates change only with an approved change request.",
  "projects.governance.baseline.go": "Yes, set the baseline",
  "projects.governance.report.question": "Send the status report? Once sent it cannot be edited.",
  "projects.governance.report.go": "Yes, send",

  "projects.overview.reason.plan_over_budget": "The plan costs more than the approved budget",
  "projects.overview.reason.spend_ahead": "The budget spent is well ahead of the work done",
  "projects.governance.reason.pastTargetNoPlan":
    "The deadline has already passed and the plan has no dates: {days} working days late",
  "projects.governance.reason.spendAhead": "{spent}% of the budget is spent with {done}% of the work done",
} satisfies Translation<typeof it>;

// Projects, governance (the "Voltaria" simulation): a change request that asks for a deadline and a
// budget, plan dates typed by hand, a deadline in the past with no plan dates, spend running ahead of
// the work, and confirmations before actions that cannot be undone.
import type { Translation } from "../types";
import type it from "../it/progetti-governo";

export default {
  "progetti.governo.cr.proposedEnd": "New deadline (optional)",
  "progetti.governo.cr.proposedBudget": "New budget (optional)",
  "progetti.governo.cr.budgetHelp":
    "The amount in euros. It is only declared here: the budget changes with a revision in Finance.",
  "progetti.governo.cr.endHelp": "If the change request is approved, this becomes the project deadline.",
  "progetti.governo.cr.deadline": "Deadline: from {from} to {to}",
  "progetti.governo.cr.deadlineNew": "Deadline: to {to}",
  "progetti.governo.cr.budget": "Budget: from {from} to {to}",
  "progetti.governo.cr.budgetNew": "Budget: to {to}",
  "progetti.governo.cr.budgetViaFinance": "The budget is updated with a revision in Finance.",
  "progetti.governo.cr.deadlineApplied": "Approved: the project deadline is now the new one.",
  "progetti.governo.cr.reason": "Reason",
  "progetti.governo.cr.openTitle": "Change requests to decide",
  "progetti.governo.cr.noReason": "No reason written.",

  "progetti.governo.dates.start": "Start",
  "progetti.governo.dates.end": "End",
  "progetti.governo.dates.save": "Save the dates",
  "progetti.governo.dates.help": "You can type past dates too. Items that depend on this one move accordingly.",
  "progetti.governo.dates.both": "Enter both the start and the end.",
  "progetti.governo.dates.order": "The end is before the start.",

  "progetti.governo.confirm.cancel": "Cancel",
  "progetti.governo.autoPlan.question": {
    one: "I will give dates to 1 item: it starts today and lasts 5 days, respecting dependencies. Items that already have dates do not change.",
    other:
      "I will give dates to {count} items: they start today and last 5 days each, respecting dependencies. Items that already have dates do not change.",
  },
  "progetti.governo.autoPlan.go": "Yes, plan them",
  "progetti.governo.baseline.question":
    "Set the baseline? Today's plan becomes the reference and cannot be changed: dates and estimates change only with an approved change request.",
  "progetti.governo.baseline.go": "Yes, set the baseline",
  "progetti.governo.report.question": "Send the status report? Once sent it cannot be edited.",
  "progetti.governo.report.go": "Yes, send",

  "progetti.overview.reason.spend_ahead": "The budget spent is well ahead of the work done",
  "progetti.governo.reason.pastTargetNoPlan":
    "The deadline has already passed and the plan has no dates: {days} working days late",
  "progetti.governo.reason.spendAhead": "{spent}% of the budget is spent with {done}% of the work done",
} satisfies Translation<typeof it>;

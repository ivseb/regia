// Traduzione inglese di it/budgetCheck.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/budgetCheck";

export default {
  "budgetCheck.warning": "Budget not approved.",
  "budgetCheck.warningState.none":
    "The request has no budget yet: write it in “Budget and costs” and submit it for approval.",
  "budgetCheck.warningState.draft": "The budget proposal is still a draft: complete it and submit it for approval.",
  "budgetCheck.warningState.submitted":
    "The budget proposal is waiting for a decision: the request is approved after the budget.",
  "budgetCheck.project.running": "Work started without an approved budget.",
  "budgetCheck.project.draft": "The proposal is still a draft: it has to be completed and submitted for approval.",
  "budgetCheck.project.submitted": "The proposal is waiting for the decision of whoever approves budgets.",
  "budgetCheck.project.byFinance": "Whoever looks after finance prepares it.",
  "budgetCheck.project.byRequest":
    "It is written in request {requests}, under “Budget and costs”: whoever follows the request or finance prepares it.",
  "budgetCheck.project.byHiddenRequest":
    "It is written in the request the project comes from: whoever follows the request or finance prepares it.",
  "budgetCheck.state.none": "none",
  "budgetCheck.state.draft": "draft",
  "budgetCheck.state.submitted": "awaiting approval",
  "budgetCheck.state.approved": "approved",
  "budgetCheck.num.estimate": "Estimate {amount}",
  "budgetCheck.num.approved": "approved {amount}",
  "budgetCheck.num.budget": "budget {amount} ({state})",
  "budgetCheck.num.noBudget": "no budget",
  "budgetCheck.title": "Budget check in the process",
  "budgetCheck.offerOff":
    "The “{process}” process doesn't check the budget before {steps}: a request can be approved without an approved budget. Turn the check on?",
  "budgetCheck.offerOn":
    "The “{process}” process checks the budget before {steps}. You can change the check or remove it.",
  "budgetCheck.mode.strict": "An approved budget is required",
  "budgetCheck.mode.soft":
    "It's enough that the budget isn't pending: a request without a budget goes ahead, one with a draft or pending budget waits",
  "budgetCheck.mode.off": "No budget check",
  "budgetCheck.save": "Apply to the process",
  "budgetCheck.saveHint": "A new process version is created; requests waiting before approval move to the new version.",
  "budgetCheck.saved": "Done: the process has a new version.",
  "budgetCheck.draft": "The process has an open draft: publish or discard it, then change the check.",
  "budgetCheck.confirmTitle": "Before “{step}”",
  "budgetCheck.confirmGo": "Go ahead anyway",
  "budgetCheck.confirmBack": "Cancel",
} satisfies Translation<typeof it>;

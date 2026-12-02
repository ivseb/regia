// The budget in the request summary and the “approved budget required” check (usability review, N2 and G5).
import type { Translation } from "../types";
import type it from "../it/controllo-budget";

export default {
  "scheda.action.budget_unapproved": "Budget not approved",
  "budgetCheck.warning": "Budget not approved.",
  "budgetCheck.warningState.nessuno": "The request has no budget yet: prepare it in Finance and submit it for approval.",
  "budgetCheck.warningState.bozza": "The budget proposal is still a draft: complete it and submit it for approval.",
  "budgetCheck.warningState.inviato": "The budget proposal is waiting for a decision: the request is approved after the budget.",
  "budgetCheck.project": "The project and the requests it comes from have no approved budget: starting execution asks for confirmation.",
  "budgetCheck.state.nessuno": "none",
  "budgetCheck.state.bozza": "draft",
  "budgetCheck.state.inviato": "awaiting approval",
  "budgetCheck.state.approvato": "approved",
  "budgetCheck.num.estimate": "Estimate {amount}",
  "budgetCheck.num.approved": "approved {amount}",
  "budgetCheck.num.budget": "budget {amount} ({state})",
  "budgetCheck.num.noBudget": "no budget",
  "budgetCheck.title": "Budget check in the process",
  "budgetCheck.offerOff": "The “{process}” process doesn't check the budget before {steps}: a request can be approved with its budget still in draft. Turn the check on?",
  "budgetCheck.offerOn": "The “{process}” process checks the budget before {steps}. You can change the check or remove it.",
  "budgetCheck.mode.strict": "An approved budget is always required",
  "budgetCheck.mode.soft": "Block only when there is a budget not yet approved (draft or awaiting approval)",
  "budgetCheck.mode.off": "No check: the budget is approved whenever",
  "budgetCheck.save": "Apply to the process",
  "budgetCheck.saveHint": "A new process version is created; requests waiting before approval move to the new version.",
  "budgetCheck.saved": "Done: the process has a new version.",
  "budgetCheck.draft": "The process has an open draft: publish or discard it, then change the check.",
  "budgetCheck.confirmTitle": "Before “{step}”",
  "budgetCheck.confirmGo": "Go ahead anyway",
  "budgetCheck.confirmBack": "Cancel",
} satisfies Translation<typeof it>;

// Traduzione inglese di it/withdrawal.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/withdrawal";

export default {
  "withdrawal.budgetWithdrawn": "Withdrawn:",
  "withdrawal.button": "Withdraw the approval request",
  "withdrawal.buttonBudget": "Withdraw the budget to change it",
  "withdrawal.buttonShort": "Withdraw",
  "withdrawal.hint": "The decision is no longer needed: whoever had to decide gets a notice.",
  "withdrawal.hintStage":
    "The decision is no longer needed: the request goes back to the previous stage and whoever had to decide gets a notice.",
  "withdrawal.hintBudget": "The version goes back to draft: you can fix it and submit it again.",
  "withdrawal.hintTransfer": "The transfer is marked as withdrawn and doesn't count in the totals.",
  "withdrawal.hintCampaign": "The campaign stays closed: you can reopen it or ask for approval again.",
  "withdrawal.reason": "Why you're withdrawing it (kept in the history)",
  "withdrawal.confirm": "Withdraw",
  "withdrawal.cancel": "Cancel",
  "withdrawal.requestedBy": "requested by {name}",
  "withdrawal.history": "withdrew the approval request (stage {stage}), reason “{reason}”",
  "withdrawal.historyBack":
    "withdrew the approval request (stage {stage}) and the request went back to {to}, reason “{reason}”",
  "withdrawal.stateWithdrawn": "withdrew the approval: from {from} back to {to}, reason “{comment}”",
  "withdrawal.status.cancelled": "Withdrawn",
} satisfies Translation<typeof it>;

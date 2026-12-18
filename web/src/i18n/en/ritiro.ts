// Ritiro delle richieste di approvazione (verifica di usabilità, B1): RitiraApprovazione.tsx, Finance.tsx.
import type { Translation } from "../types";
import type it from "../it/ritiro";

export default {
  "ritiro.budgetWithdrawn": "Withdrawn:",
  "ritiro.button": "Withdraw the approval request",
  "ritiro.buttonShort": "Withdraw",
  "ritiro.hint": "The decision is no longer needed: whoever had to decide gets a notice.",
  "ritiro.hintStage":
    "The decision is no longer needed: the request goes back to the previous stage and whoever had to decide gets a notice.",
  "ritiro.hintBudget": "The version goes back to draft: you can fix it and submit it again.",
  "ritiro.hintTransfer": "The transfer is marked as withdrawn and doesn't count in the totals.",
  "ritiro.reason": "Why you're withdrawing it (kept in the history)",
  "ritiro.confirm": "Withdraw",
  "ritiro.cancel": "Cancel",
  "ritiro.requestedBy": "requested by {name}",
  "ritiro.history": "withdrew the approval request (stage {stage}), reason “{reason}”",
  "ritiro.historyBack":
    "withdrew the approval request (stage {stage}) and the request went back to {to}, reason “{reason}”",
  "ritiro.stateWithdrawn": "withdrew the approval: from {from} back to {to}, reason “{comment}”",
  "ritiro.status.cancelled": "Withdrawn",
} satisfies Translation<typeof it>;

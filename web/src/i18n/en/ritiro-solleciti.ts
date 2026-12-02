// Withdrawing approval requests, reminders and deadlines, phase-change comment (usability review, first wave).
import type { Translation } from "../types";
import type it from "../it/ritiro-solleciti";

export default {
  "lavoro.notifications.phase.comment": "{key} moved from {from} to <b>{to}</b>{by}: “{comment}”",
  "lavoro.notifications.phase.withdrawn": "{actor} withdrew the approval request of {key}: it goes back from {from} to <b>{to}</b>, reason “{comment}”",
  "lavoro.notifications.approval.withdrawn": "{actor} <b>withdrew</b> the approval request of {key} (stage {stage}): “{reason}”. Your decision is no longer needed",
  "lavoro.notifications.approval.reminder": "{actor} <b>is asking for your decision</b> on {key}, stage {stage}",
  "lavoro.notifications.approval.overdue": "<b>Approval overdue:</b> {key}, stage {stage}, needed your decision by {due}",
  "lavoro.notifications.approval.escalation": "<b>Approval stuck past its deadline:</b> {key}, stage {stage}, waiting for {waiting}. You can send a reminder or reassign the step",

  "lavoro.elementsections.decision.cancelled": "withdrawn",

  "budget.fui.status.cancelled": "Withdrawn",
  "ritiro.budgetWithdrawn": "Withdrawn:",

  "ritiro.button": "Withdraw the approval request",
  "ritiro.buttonShort": "Withdraw",
  "ritiro.hint": "The decision is no longer needed: whoever had to decide gets a notice.",
  "ritiro.hintStage": "The decision is no longer needed: the request goes back to the previous stage and whoever had to decide gets a notice.",
  "ritiro.hintBudget": "The version goes back to draft: you can fix it and submit it again.",
  "ritiro.hintTransfer": "The transfer is marked as withdrawn and doesn't count in the totals.",
  "ritiro.reason": "Why you're withdrawing it (kept in the history)",
  "ritiro.confirm": "Withdraw",
  "ritiro.cancel": "Cancel",
  "ritiro.requestedBy": "requested by {name}",
  "ritiro.history": "withdrew the approval request (stage {stage}), reason “{reason}”",
  "ritiro.historyBack": "withdrew the approval request (stage {stage}) and the request went back to {to}, reason “{reason}”",
  "ritiro.stateWithdrawn": "withdrew the approval: from {from} back to {to}, reason “{comment}”",
  "ritiro.status.cancelled": "Withdrawn",

  "sollecito.button": "Send a reminder",
  "sollecito.done": "Reminder sent to whoever has to decide.",
  "sollecito.last": "last reminder {when}",
  "sollecito.due": "to be decided by {date}",
  "sollecito.overdue": "overdue since {date}",
  "sollecito.history": "sent a reminder for the decision (stage {stage})",
  "sollecito.historyOverdue": "the decision is overdue (stage {stage}): the approvers and the process owners were notified",
} satisfies Translation<typeof it>;

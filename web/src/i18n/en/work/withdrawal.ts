// Traduzione inglese di it/work/withdrawal.ts: le note sui testi stanno lì.
import type { Translation } from "../../types";
import type it from "../../it/work/withdrawal";

export default {
  "work.notifications.phase.comment": "{key} moved from {from} to <b>{to}</b>{by}: “{comment}”",
  "work.notifications.phase.withdrawn":
    "{actor} withdrew the approval request of {key}: it goes back from {from} to <b>{to}</b>, reason “{comment}”",
  "work.notifications.approval.withdrawn":
    "{actor} <b>withdrew</b> the approval request of {key} (stage {stage}): “{reason}”. Your decision is no longer needed",
  "work.notifications.approval.reminder": "{actor} <b>is asking for your decision</b> on {key}, stage {stage}",
  "work.notifications.approval.overdue": "<b>Approval overdue:</b> {key}, stage {stage}, needed your decision by {due}",
  "work.notifications.approval.escalation":
    "<b>Approval stuck past its deadline:</b> {key}, stage {stage}, waiting for {waiting}. You can send a reminder or reassign the step",
  "work.elementsections.decision.cancelled": "withdrawn",
} satisfies Translation<typeof it>;

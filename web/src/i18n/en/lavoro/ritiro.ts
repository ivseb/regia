// Ritiro, sollecito e scadenza delle approvazioni nelle notifiche e nella storia (verifica di usabilità, B1 e G8).
import type { Translation } from "../../types";
import type it from "../../it/lavoro/ritiro";

export default {
  "lavoro.notifications.phase.comment": "{key} moved from {from} to <b>{to}</b>{by}: “{comment}”",
  "lavoro.notifications.phase.withdrawn":
    "{actor} withdrew the approval request of {key}: it goes back from {from} to <b>{to}</b>, reason “{comment}”",
  "lavoro.notifications.approval.withdrawn":
    "{actor} <b>withdrew</b> the approval request of {key} (stage {stage}): “{reason}”. Your decision is no longer needed",
  "lavoro.notifications.approval.reminder": "{actor} <b>is asking for your decision</b> on {key}, stage {stage}",
  "lavoro.notifications.approval.overdue":
    "<b>Approval overdue:</b> {key}, stage {stage}, needed your decision by {due}",
  "lavoro.notifications.approval.escalation":
    "<b>Approval stuck past its deadline:</b> {key}, stage {stage}, waiting for {waiting}. You can send a reminder or reassign the step",
  "lavoro.elementsections.decision.cancelled": "withdrawn",
} satisfies Translation<typeof it>;

// Sollecito e scadenza delle approvazioni (verifica di usabilità, G8): RitiraApprovazione.tsx, storia.
import type { Translation } from "../types";
import type it from "../it/sollecito";

export default {
  "sollecito.button": "Send a reminder",
  "sollecito.done": "Reminder sent to whoever has to decide.",
  "sollecito.doneOne": "Reminder sent to {names}.",
  "sollecito.doneMany": "Reminder sent to {count} people: {names}.",
  "sollecito.last": "last reminder {when}",
  "sollecito.due": "to be decided by {date}",
  "sollecito.overdue": "overdue since {date}",
  "sollecito.history": "sent a reminder for the decision (stage {stage})",
  "sollecito.historyOverdue":
    "the decision is overdue (stage {stage}): the approvers and the process owners were notified",
} satisfies Translation<typeof it>;

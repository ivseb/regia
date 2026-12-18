// Traduzione inglese di it/reminder.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/reminder";

export default {
  "reminder.button": "Send a reminder",
  "reminder.done": "Reminder sent to whoever has to decide.",
  "reminder.doneOne": "Reminder sent to {names}.",
  "reminder.doneMany": "Reminder sent to {count} people: {names}.",
  "reminder.last": "last reminder {when}",
  "reminder.due": "to be decided by {date}",
  "reminder.overdue": "overdue since {date}",
  "reminder.history": "sent a reminder for the decision (stage {stage})",
  "reminder.historyOverdue":
    "the decision is overdue (stage {stage}): the approvers and the process owners were notified",
} satisfies Translation<typeof it>;

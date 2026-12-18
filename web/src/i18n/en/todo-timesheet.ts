// Traduzione inglese di it/todo-timesheet.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/todo-timesheet";

export default {
  "todo.ts.approve": "Approve",
  "todo.ts.reject": "Reject",
  "todo.ts.confirm": "Confirm rejection",
  "todo.ts.cancel": "Cancel",
  "todo.ts.reason": "Reason for rejecting",
  "todo.ts.reasonHint": "Required: the person reads it and fixes the week.",
  "todo.ts.reasonRequired": "Write the reason for rejecting.",
  "todo.ts.open": "Open the timesheet",
  "todo.ts.detail": "Hours per day",
  "todo.ts.total": "Total: {time}",
  "todo.ts.approved": "{member}'s week approved.",
  "todo.ts.rejected": "{member}'s week rejected: they can fix it.",
} satisfies Translation<typeof it>;

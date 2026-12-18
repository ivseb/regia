// Traduzione inglese di it/todo-merge.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/todo-merge";

export default {
  "todo.s.kind.budget": "Budget to prepare",
  "todo.s.askedBy": "Asked by {name}",
  "todo.s.budgetState.nessuno": "No budget",
  "todo.s.budgetState.bozza": "Draft budget",
  "todo.s.budgetState.rinviato": "Deferred: to be resubmitted",
  "todo.s.prepareBudget": "Prepare the budget",
  "todo.s.waitingNow": "Waiting for a moment",
  "todo.s.waitingSince": "Waiting since {date}",
  "todo.s.blockedTitle": "Stuck: {label}",

  "todo.time.correction": "{member} asks to correct the week {week}: “{reason}”",
  "todo.time.reopen": "Reopen the week",
  "todo.time.keepClosed": "Keep it closed",
  "todo.time.keepReason": "Why you keep it closed (the person will read it)",
  "todo.time.reopenReason": "Reason for reopening (optional, the person will read it)",
  "todo.time.reopened": "{member}'s week reopened: they can correct the hours and send it again.",
  "todo.time.keptClosed": "{member}'s week kept closed.",
} satisfies Translation<typeof it>;

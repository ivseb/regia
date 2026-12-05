import type { Translation } from "../types";
import type it from "../it/dafare-unione";

export default {
  "dafare.s.kind.budget": "Budget to prepare",
  "dafare.s.askedBy": "Asked by {name}",
  "dafare.s.budgetState.nessuno": "No budget",
  "dafare.s.budgetState.bozza": "Draft budget",
  "dafare.s.budgetState.rinviato": "Deferred: to be resubmitted",
  "dafare.s.prepareBudget": "Prepare the budget",
  "dafare.s.waitingNow": "Waiting for a moment",
  "dafare.s.waitingSince": "Waiting since {date}",
  "dafare.s.blockedTitle": "Stuck: {label}",

  "dafare.time.correction": "{member} asks to correct the week {week}: “{reason}”",
  "dafare.time.reopen": "Reopen the week",
  "dafare.time.keepClosed": "Keep it closed",
  "dafare.time.keepReason": "Why you keep it closed (the person will read it)",
  "dafare.time.reopenReason": "Reason for reopening (optional, the person will read it)",
  "dafare.time.reopened": "{member}'s week reopened: they can correct the hours and send it again.",
  "dafare.time.keptClosed": "{member}'s week kept closed.",
} satisfies Translation<typeof it>;

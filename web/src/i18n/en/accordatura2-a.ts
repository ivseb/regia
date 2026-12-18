import type { Translation } from "../types";
import type it from "../it/accordatura2-a";

export default {
  "accordatura2.a.edit": "Edit",
  "accordatura2.a.inApproval": "In approval: to edit it, withdraw the approval request.",
  "accordatura2.a.closedFinal": "It is closed: it can no longer be edited.",
  "accordatura2.a.closedFinalCorrect":
    "It is closed: it can no longer be edited. Whoever manages the process can correct the phase from «More».",
  "accordatura2.a.back.phase": "Goes back to «{phase}»: whoever sent it corrects it and sends it again.",
  "accordatura2.a.back.phaseWork": "Goes back to “{phase}”: work resumes from there.",
  "accordatura2.a.back.resume": "Resumes from «{phase}»: the earlier phase is not lost.",
  "accordatura2.a.back.pause": "Stops in «{phase}» without losing the phase: it resumes when needed.",
  "accordatura2.a.back.reject": "Closes it: it will not be done.",
  "accordatura2.a.back.close": "Closes it without completing it.",
  "accordatura2.a.back.phaseM": "Goes back to «{phase}»: whoever sent it corrects it and sends it again.",
  "accordatura2.a.back.rejectM": "Closes it: it will not be done.",
  "accordatura2.a.back.closeM": "Closes it without completing it.",
  "accordatura2.a.deferExplainAtti":
    "“Defer” moves the item to another meeting. “Reject” stays on the meeting record: the request is not closed from here.",
  "accordatura2.a.deferExplain":
    "«Defer» postpones the decision to another session: the request stays where it is. «Reject» closes it instead: it will not be done.",
} satisfies Translation<typeof it>;

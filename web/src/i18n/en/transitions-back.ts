// Traduzione inglese di it/transitions-back.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/transitions-back";

export default {
  "transitions.back.phase": "Goes back to «{phase}»: whoever sent it corrects it and sends it again.",
  "transitions.back.phaseWork": "Goes back to “{phase}”: work resumes from there.",
  "transitions.back.resume": "Resumes from «{phase}»: the earlier phase is not lost.",
  "transitions.back.pause": "Stops in «{phase}» without losing the phase: it resumes when needed.",
  "transitions.back.reject": "Closes it: it will not be done.",
  "transitions.back.close": "Closes it without completing it.",
  "transitions.back.phaseM": "Goes back to «{phase}»: whoever sent it corrects it and sends it again.",
  "transitions.back.rejectM": "Closes it: it will not be done.",
  "transitions.back.closeM": "Closes it without completing it.",
  "transitions.back.withdraw": "Closes it at the requester's request: it will not be done.",
  "transitions.back.withdrawM": "Closes it at the requester's request: it will not be done.",
} satisfies Translation<typeof it>;

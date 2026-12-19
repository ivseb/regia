// Traduzione inglese di it/errors-separation.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/errors-separation";

export default {
  "errors.validation.separation.blocked":
    "The roles {roles} are incompatible for {members}: the organization does not allow them together.",
  "errors.validation.approval.recompute_reason": "Write why you are recalculating who signs: it stays in the log.",
  "errors.validation.approval.recompute_closed":
    "The step is already decided or does not ask for a role: there is nothing to recalculate.",
  "errors.validation.approval.recompute_nobody": "Nobody has the role any more: assign it before recalculating.",
} satisfies Translation<typeof it>;

// Traduzione inglese di it/settings-separation-audit.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-separation-audit";

export default {
  "settings.audit.action.approval.step.recompute_signers": "Signers of a step recalculated",
  "settings.audit.action.approval.step.climbed": "Step moved up a level because nobody there could sign",
  "settings.audit.action.role.separation_mode": "Rule on incompatible roles changed",
  "settings.audit.action.role.opener_may_sign": "Rule on who opens and approves a request changed",
  "settings.audit.action.role.incompatibility": "Incompatible roles updated",
} satisfies Translation<typeof it>;

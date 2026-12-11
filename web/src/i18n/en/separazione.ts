import type { Translation } from "../types";
import type it from "../it/separazione";

export default {
  "separazione.byAdmin": "This step is not yours: you decide it as administrator. The decision is recorded as such in the history and in the audit log.",
  "separazione.byAdmin.requested": "You asked for this approval: as administrator you can decide it anyway. The decision is recorded as such in the history and in the audit log.",
  "separazione.byAdmin.decided": "You already decided another step: as administrator you can decide this one too. The decision is recorded as such in the history and in the audit log.",
  "separazione.byAdmin.approve": "Approve as administrator",
  "separazione.aspetta": "The approval “{stage}” is waiting for {who}",
  "separazione.puoi": "As administrator you can decide it yourself.",
  "separazione.decidi": "Decide as administrator",
  "separazione.dafare": "You asked for it: you decide it as administrator, with a reason",
  "separazione.apri": "Open the approval",
  "separazione.byAdmin.why": "Why you decide as administrator (stays in the history)",
  "separazione.byAdmin.reason": "Why you decide as administrator (read by whoever would have decided)",
  "separazione.notYou.decided": "You already decided another step of this approval: this one is decided by the others of the step or their substitute.",
  "separazione.notYou.requested": "You asked for this approval: it is decided by the others of the step or their substitute.",
} satisfies Translation<typeof it>;

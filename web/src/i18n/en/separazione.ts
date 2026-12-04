import type { Translation } from "../types";
import type it from "../it/separazione";

export default {
  "separazione.byAdmin": "This step is not yours: you decide it as administrator. The decision is recorded as such in the history and in the audit log.",
  "separazione.byAdmin.reason": "Why you decide as administrator (read by whoever would have decided)",
  "separazione.notYou.decided": "You already decided another step of this approval: this one is decided by the others of the step or their substitute.",
  "separazione.notYou.requested": "You asked for this approval: it is decided by the others of the step or their substitute.",
} satisfies Translation<typeof it>;

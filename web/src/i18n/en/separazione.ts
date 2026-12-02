import type { Translation } from "../types";
import type it from "../it/separazione";

export default {
  "separazione.notYou.decided": "You already decided another step of this approval: this one is decided by the others of the step or their substitute.",
  "separazione.notYou.requested": "You asked for this approval: it is decided by the others of the step or their substitute.",
} satisfies Translation<typeof it>;

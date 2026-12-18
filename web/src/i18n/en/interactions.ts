// Traduzione inglese di it/interactions.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/interactions";

export default {
  "interactions.notSaved": "You have unsaved changes. If you leave this page they will be lost. Leave anyway?",
  "interactions.durationInvalid": "“{text}” is not a duration: write for example 1h30, 1.5, 2 hours or 45 min.",
} satisfies Translation<typeof it>;

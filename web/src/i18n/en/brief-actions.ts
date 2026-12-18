// Traduzione inglese di it/brief-actions.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/brief-actions";

export default {
  "brief.canDo": "Your turn: you can «{step}».",
  "brief.canAdvance": "Your turn: you can move the request on to the «{phase}» phase.",
  "brief.canUnblock":
    "Your turn: something is still missing before moving on, you will find it at the top under the buttons.",
  "brief.goTop": "Go to the buttons",
} satisfies Translation<typeof it>;

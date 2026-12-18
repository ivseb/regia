// Traduzione inglese di it/projects-stalled.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/projects-stalled";

export default {
  "projects.ferme.quiet": {
    one: 'One part is waiting for the gate of the "{phase}" phase, already being approved.',
    other: '{count} parts are waiting for the gate of the "{phase}" phase, already being approved.',
  },
  "projects.ferme.accepted": {
    one: "One has already been accepted by its area.",
    other: "{count} have already been accepted by their areas.",
  },
  "projects.ferme.plan": "Open the plan",
} satisfies Translation<typeof it>;

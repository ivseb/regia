// Parts of the project held by a phase gate: the notice in the project header, for whoever coordinates.
import type { Translation } from "../types";
import type it from "../it/progetti-ferme";

export default {
  "progetti.ferme.title": {
    one: "One part is on hold: it is waiting for the gate of the phase “{phase}”",
    other: "{count} parts are on hold: they are waiting for the gate of the phase “{phase}”",
  },
  "progetti.ferme.open": "Gate approval has not been requested yet: until it is approved, the parts of the following phases cannot start.",
  "progetti.ferme.quiet": {
    one: "One part is waiting for the gate of the \"{phase}\" phase, already being approved.",
    other: "{count} parts are waiting for the gate of the \"{phase}\" phase, already being approved.",
  },
  "progetti.ferme.rejected": "Gate approval was rejected: until it is approved, the parts of the following phases cannot start.",
  "progetti.ferme.accepted": { one: "One has already been accepted by its area.", other: "{count} have already been accepted by their areas." },
  "progetti.ferme.ask": "Request gate approval",
  "progetti.ferme.plan": "Open the plan",
} satisfies Translation<typeof it>;

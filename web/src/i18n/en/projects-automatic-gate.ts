// Traduzione inglese di it/projects-automatic-gate.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/projects-automatic-gate";

export default {
  "projects.autoGate.documents": {
    one: "Opens by itself once this is approved:",
    other: "Opens by itself once these are approved:",
  },
  "projects.autoGate.author": "written by {name}",
  "projects.autoGate.previous": "Opens by itself after “{name}”, once the required documents are approved.",
  "projects.autoGate.work": "Opens by itself once the work of the phase is done. No documents are required here.",
  "projects.autoGate.check":
    "There are no required documents and no work in the plan here. When the phase is over, press “Check now”.",
  "projects.autoGate.ready": "Nothing is missing: it will open by itself shortly.",
  "projects.autoGate.wasRejected": "It had been rejected. It no longer needs a signature: press “Check now”.",
  "projects.autoGate.checkNow": "Check now",
  "projects.autoGate.opened": "It opened by itself on {date}, without a signature.",
  "projects.autoGate.toggle": "Hold the next phase while something is missing",
  "projects.autoGate.head": "the gate opens by itself",
  "projects.autoGate.headMissing": {
    one: "the gate opens by itself: one document is missing",
    other: "the gate opens by itself: {count} documents are missing",
  },
  "projects.autoGate.plan": "opens by itself",
  "projects.autoGate.held": "The gate of phase “{phase}” is still closed",
  "projects.autoGate.history.documents": "Gate “{phase}” opened by itself: all required documents are approved",
  "projects.autoGate.history.work": "Gate “{phase}” opened by itself: the work of the phase is done",
  "projects.autoGate.history.check": "opened gate “{phase}”: the phase has no required documents",
} satisfies Translation<typeof it>;

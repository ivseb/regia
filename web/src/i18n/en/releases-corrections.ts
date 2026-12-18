// Traduzione inglese di it/releases-corrections.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "releases.fix.collega": "Link a change",
  "releases.fix.cambia": "Change the change",
  "releases.fix.titleLink": "Link a change to this release",
  "releases.fix.titleChange": "Replace the change of this release",
  "releases.fix.richiesta": "Request (optional)",
  "releases.fix.nota":
    "The change is written on the release and on the deployments of the same version. Gate decisions already taken do not change: they stay as they were, with the change they had.",
  "releases.fix.conferma": "Save the change",
  "releases.fix.annulla": "Cancel",
  "releases.fix.now": "It is {change} now: pick the right one.",
  "releases.fix.serveChange": "Pick a change or type its number.",
  "releases.cancelReg.open": "Cancel this registration",
  "releases.cancelReg.titolo": "Cancel the registration of this release?",
  "releases.cancelReg.testo":
    'The release no longer counts as out: it disappears from the list and from what runs in production, and the plan goes back to "planned", ready to be registered again. The change and the gate decisions stay as they are. Only what was registered by hand can be cancelled.',
  "releases.cancelReg.motivo": "Why it is cancelled",
  "releases.cancelReg.conferma": "Yes, cancel the registration",
  "releases.cancelReg.no": "Do not cancel",
  "releases.cancelReg.fatta": "Registration cancelled by {nome} on {quando}: {motivo}",
} satisfies Source;

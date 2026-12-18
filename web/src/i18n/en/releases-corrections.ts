// Traduzione inglese di it/releases-corrections.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "releases.correggi.collega": "Link a change",
  "releases.correggi.cambia": "Change the change",
  "releases.correggi.titoloCollega": "Link a change to this release",
  "releases.correggi.titoloCambia": "Replace the change of this release",
  "releases.correggi.richiesta": "Request (optional)",
  "releases.correggi.nota":
    "The change is written on the release and on the deployments of the same version. Gate decisions already taken do not change: they stay as they were, with the change they had.",
  "releases.correggi.conferma": "Save the change",
  "releases.correggi.annulla": "Cancel",
  "releases.correggi.adesso": "It is {change} now: pick the right one.",
  "releases.correggi.serveChange": "Pick a change or type its number.",
  "releases.annullaReg.apri": "Cancel this registration",
  "releases.annullaReg.titolo": "Cancel the registration of this release?",
  "releases.annullaReg.testo":
    'The release no longer counts as out: it disappears from the list and from what runs in production, and the plan goes back to "planned", ready to be registered again. The change and the gate decisions stay as they are. Only what was registered by hand can be cancelled.',
  "releases.annullaReg.motivo": "Why it is cancelled",
  "releases.annullaReg.conferma": "Yes, cancel the registration",
  "releases.annullaReg.no": "Do not cancel",
  "releases.annullaReg.fatta": "Registration cancelled by {nome} on {quando}: {motivo}",
} satisfies Source;

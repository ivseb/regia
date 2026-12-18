// Correcting a release that is already out: link or replace the change, cancel a manual registration
// (pages/devsecops/CorreggiRilascio.tsx; server: devsecops/release_void.go).
import type { Source } from "../types";

export default {
  "rilasci.correggi.collega": "Link a change",
  "rilasci.correggi.cambia": "Change the change",
  "rilasci.correggi.titoloCollega": "Link a change to this release",
  "rilasci.correggi.titoloCambia": "Replace the change of this release",
  "rilasci.correggi.richiesta": "Request (optional)",
  "rilasci.correggi.nota":
    "The change is written on the release and on the deployments of the same version. Gate decisions already taken do not change: they stay as they were, with the change they had.",
  "rilasci.correggi.conferma": "Save the change",
  "rilasci.correggi.annulla": "Cancel",
  "rilasci.correggi.adesso": "It is {change} now: pick the right one.",
  "rilasci.correggi.serveChange": "Pick a change or type its number.",
  "rilasci.annullaReg.apri": "Cancel this registration",
  "rilasci.annullaReg.titolo": "Cancel the registration of this release?",
  "rilasci.annullaReg.testo":
    'The release no longer counts as out: it disappears from the list and from what runs in production, and the plan goes back to "planned", ready to be registered again. The change and the gate decisions stay as they are. Only what was registered by hand can be cancelled.',
  "rilasci.annullaReg.motivo": "Why it is cancelled",
  "rilasci.annullaReg.conferma": "Yes, cancel the registration",
  "rilasci.annullaReg.no": "Do not cancel",
  "rilasci.annullaReg.fatta": "Registration cancelled by {nome} on {quando}: {motivo}",
} satisfies Source;

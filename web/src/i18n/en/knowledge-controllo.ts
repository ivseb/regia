// “Controlled document” dialog: after changing who signs an already approved document, offer the new review (K6).
import type { Translation } from "../types";
import type it from "../it/knowledge-controllo";

export default {
  "knowledge.control.salvato": "Saved: the people have changed.",
  "knowledge.control.servePerFirmare":
    "Version {version} is already approved: for the new people to sign it a new review is needed. You can start it now and send it straight to the signers.",
  "knowledge.control.avvia": "Start the new review and send it to the signers",
  "knowledge.control.piuTardi": "Later",
  "knowledge.control.nonSiPuo": "A new review cannot be started from here: use the document's buttons.",
  "knowledge.control.firma.tutti": "Everyone must sign.",
  "knowledge.control.firma.uno": "One signature is enough.",
  "knowledge.control.firma.misto":
    "It depends on the step: in some everyone must sign, in others one signature is enough.",
  "knowledge.control.firma.regola": "This is set by the “Who approves” rule for controlled documents.",
  "knowledge.control.firma.cambia": "Change in Who approves",
  "knowledge.nonControllato.completo.titolo": "Marked complete in the plan · page not controlled",
  "knowledge.nonControllato.completo.testo":
    "In the project's document plan this document shows as “Complete”: the author handed it over, but the page is not controlled, so it has no approved version. To have it approved, make it controlled.",
} satisfies Translation<typeof it>;

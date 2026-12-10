// “Controlled document” dialog: after changing who signs an already approved document, offer the new review (K6).
import type { Translation } from "../types";
import type it from "../it/knowledge-controllo";

export default {
  "knowledge.control.salvato": "Saved: the people have changed.",
  "knowledge.control.servePerFirmare": "Version {version} is already approved: for the new people to sign it a new review is needed. You can start it now and send it straight to the signers.",
  "knowledge.control.avvia": "Start the new review and send it to the signers",
  "knowledge.control.piuTardi": "Later",
  "knowledge.control.nonSiPuo": "A new review cannot be started from here: use the document's buttons.",
} satisfies Translation<typeof it>;

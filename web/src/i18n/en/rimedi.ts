// The vulnerability fix flow (pages/vulnerabilita/Rimedi.tsx, Avviso.tsx;
// internal/modules/devsecops/remedies.go): the advisory, the grouped remedies, the impact card.
import type { Source } from "../types";

export default {
  "rimedi.avviso.leggi": "Read the advisory",
  "rimedi.avviso.leggi_n": "Advisory {n}",
  "rimedi.avviso.senza_descrizione": "The scanner did not report a description: the original advisory says what it is about.",

  // The "Prepare the fix" button switched off: why, and where it is unlocked.
  "rimedi.op.spento.none": "Action not yet approved for this application: no action is set up for its service.",
  "rimedi.op.sblocca.prepara": "Go to “Get vulnerabilities ready”",
  "rimedi.op.sblocca.azioni": "Go to the allowed actions",
} satisfies Source;

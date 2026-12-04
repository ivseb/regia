// The vulnerability fix flow (pages/vulnerabilita/Rimedi.tsx, Avviso.tsx;
// internal/modules/devsecops/remedies.go): the advisory, the grouped remedies, the impact card.
import type { Source } from "../types";

export default {
  "rimedi.avviso.leggi": "Read the advisory",
  "rimedi.avviso.leggi_n": "Advisory {n}",
  "rimedi.avviso.senza_descrizione": "The scanner did not report a description: the original advisory says what it is about.",
} satisfies Source;

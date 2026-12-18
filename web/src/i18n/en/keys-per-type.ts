// Traduzione inglese di it/keys-per-type.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/keys-per-type";

export default {
  "keys.precedenti.etichetta": "formerly {keys}",
  "keys.precedenti.spiega":
    "Keys this item had before per-type numbering: links, searches and commit messages that use them still lead here.",
} satisfies Translation<typeof it>;

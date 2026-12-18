// Traduzione inglese di it/settings-work-types.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-work-types";

export default {
  "settings.tipiLavoro.sistema":
    "System type: with no items it can be archived like the others, and reactivated at any time.",
  "settings.tipiLavoro.sistemaConElementi":
    "System type with {count} items: it can only be archived once it has none (move or delete them).",
} satisfies Translation<typeof it>;

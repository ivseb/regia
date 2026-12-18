// Traduzione inglese di it/settings-option-names.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-option-names";

export default {
  "settings.etichette.titolo": "Translations",
  "settings.etichette.riassunto": "{n} of {total} in English",
  "settings.etichette.opzioniGuida":
    "The English name of each value, shown to people who use the interface in English. Left empty it follows the Italian name, which stays the one conditions and processes use.",
  "settings.etichette.faseGuida":
    "The English name of the phase, shown to people who use the interface in English. Left empty it follows the Italian name, which stays the one transitions, conditions and code use.",
  "settings.etichette.opzioneInglese": 'English name of "{name}"',
  "settings.etichette.faseInglese": "English name",
  "settings.etichette.nomeItaliano": "Name",
  "settings.etichette.inglese": "English",
} satisfies Translation<typeof it>;

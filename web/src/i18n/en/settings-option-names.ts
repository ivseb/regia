// Traduzione inglese di it/settings-option-names.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-option-names";

export default {
  "settings.etichette.titolo": "Translations",
  "settings.etichette.summary": "{n} of {total} in English",
  "settings.etichette.optionsGuide":
    "The English name of each value, shown to people who use the interface in English. Left empty it follows the Italian name, which stays the one conditions and processes use.",
  "settings.etichette.stageGuide":
    "The English name of the phase, shown to people who use the interface in English. Left empty it follows the Italian name, which stays the one transitions, conditions and code use.",
  "settings.etichette.englishOption": 'English name of "{name}"',
  "settings.etichette.stageEnglish": "English name",
  "settings.etichette.italianName": "Name",
  "settings.etichette.inglese": "English",
} satisfies Translation<typeof it>;

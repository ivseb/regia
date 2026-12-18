// Traduzione inglese di it/work-catalog.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/work-catalog";

export default {
  "work.catalogo.search": "Search the catalogue",
  "work.catalogo.searchPlaceholder": "Search, for example “access”",
  "work.catalogo.noMatch": "No entry matches “{text}”.",
  "work.catalogo.other": "Other",
  "work.catalogo.startNamed": "Start: {name}",
  "work.catalogo.stepN": "Step {n}",
  "work.catalogo.missing": "Some required answers are missing: go back to the steps marked with an asterisk.",
  "work.catalogo.missingNamed": "Required answers are missing: {cosa}. Go back to their step and fill them in.",
  "work.catalogo.similarHint":
    "Someone may have already asked for the same thing. If this is it, add yourself: no need to duplicate it.",
  "work.catalogo.itIsThis": "This is it",
  "work.catalogo.notThis": "No, it is different",
  "work.catalogo.supportText": "I have the same need: I am adding myself to this request.",
} satisfies Translation<typeof it>;

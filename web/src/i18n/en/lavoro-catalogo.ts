import type { Translation } from "../types";
import type it from "../it/lavoro-catalogo";

export default {
  "lavoro.catalogo.search": "Search the catalogue",
  "lavoro.catalogo.searchPlaceholder": "Search, for example “access”",
  "lavoro.catalogo.noMatch": "No entry matches “{text}”.",
  "lavoro.catalogo.other": "Other",
  "lavoro.catalogo.startNamed": "Start: {name}",
  "lavoro.catalogo.stepN": "Step {n}",
  "lavoro.catalogo.missing": "Some required answers are missing: go back to the steps marked with an asterisk.",
  "lavoro.catalogo.missingNamed": "Required answers are missing: {cosa}. Go back to their step and fill them in.",
  "lavoro.catalogo.similarHint":
    "Someone may have already asked for the same thing. If this is it, add yourself: no need to duplicate it.",
  "lavoro.catalogo.itIsThis": "This is it",
  "lavoro.catalogo.notThis": "No, it is different",
  "lavoro.catalogo.supportText": "I have the same need: I am adding myself to this request.",
} satisfies Translation<typeof it>;

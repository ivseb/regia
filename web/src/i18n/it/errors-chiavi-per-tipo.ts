// Errori delle chiavi con prefisso per tipo (engine/chiavi.go): i prefissi non sono chiavi di spazio.
import type { Source } from "../types";

export default {
  "errors.validation.space_key_reserved": "La chiave {key} è riservata: è il prefisso delle chiavi di un tipo di elemento (es. WP-3, TC-12). Scegline un'altra.",
} satisfies Source;

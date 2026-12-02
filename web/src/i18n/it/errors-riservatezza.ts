// Messaggi di validazione della riservatezza (internal/engine/riservatezza.go).
import type { Source } from "../types";

export default {
  "errors.validation.confidential_inherited": "La riservatezza viene dalla richiesta madre: si cambia da lì.",
  "errors.validation.group_not_found": "Il gruppo indicato non esiste.",
} satisfies Source;

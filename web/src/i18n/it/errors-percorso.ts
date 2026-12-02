// Messaggi di validazione del percorso della richiesta.
import type { Source } from "../types";

export default {
  "errors.validation.element.correct_phase_not_needed": "La richiesta non è in una fase finale o fuori percorso, oppure non ha fasi a cui tornare.",
  "errors.validation.element.correct_phase_target": "Si torna solo in una fase che la richiesta ha già attraversato.",
  "errors.validation.percorso.of_request": "Il percorso è di una richiesta o di un impatto.",
} satisfies Source;

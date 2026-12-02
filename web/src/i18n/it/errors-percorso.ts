// Messaggi di validazione del percorso della richiesta.
import type { Source } from "../types";

export default {
  "errors.validation.element.correct_phase_not_needed": "Non ci sono fasi già attraversate a cui tornare.",
  "errors.validation.element.correct_phase_target": "Si torna solo in una fase già attraversata.",
  "errors.validation.process.proposal_not_needed": "Il processo ha già questo aggiornamento, oppure non serve nella fase in cui si trova.",
  "errors.validation.percorso.of_request": "Il percorso è di una richiesta o di un impatto.",
} satisfies Source;

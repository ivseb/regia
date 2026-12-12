// Registro di audit: disaccordo sull'esito di una valutazione (internal/modules/reviews/disaccordo.go) e tranche
// del budget di un progetto (internal/modules/projects/tranche.go).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.review.dispute": "Disaccordo aperto sull'esito di una valutazione",
  "configurazione.audit.action.review.dispute_decide": "Disaccordo sull'esito deciso dal livello sopra",
  "configurazione.audit.action.projects.tranche": "Tranche di budget sbloccata",
} satisfies Source;

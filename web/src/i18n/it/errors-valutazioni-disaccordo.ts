// Errori del disaccordo sull'esito di una valutazione.
import type { Source } from "../types";

export default {
  "errors.validation.reviews.dispute_not_concluded": "Il disaccordo si apre sull'esito di una valutazione conclusa e in vigore.",
  "errors.validation.reviews.dispute_open": "Il disaccordo è già aperto: aspetta la decisione del livello sopra.",
  "errors.validation.reviews.dispute_decided": "Sul disaccordo ha già deciso il livello sopra. Per rifare la valutazione se ne apre una nuova.",
  "errors.validation.reviews.dispute_subject_closed": "La richiesta o il progetto è chiuso: l'esito non si discute più.",
  "errors.validation.reviews.dispute_none": "Non c'è un disaccordo da decidere su questa valutazione.",
} satisfies Source;

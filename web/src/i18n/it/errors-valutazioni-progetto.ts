// Errori delle valutazioni sul progetto e sul work package (docs/sviluppo/valutazioni-progetto.md).
import type { Source } from "../types";

export default {
  "errors.validation.reviews.scope_mismatch": "Il tipo «{name}» non si apre qui: guarda il suo ambito (richiesta e impatto, oppure progetto e work package).",
  "errors.validation.reviews.wp_not_of_project": "Il work package non è di questo progetto.",
} satisfies Source;

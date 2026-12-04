// Errori dei rilievi inseriti a mano (internal/modules/devsecops/vulnmanual.go, ops.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.manual_future": "La data del rilievo non può essere nel futuro.",
  "errors.validation.devsecops.manual_duplicate": "Su questa applicazione c'è già un rilievo con questo identificativo.",
  "errors.validation.devsecops.manual_no_fix": "Un rilievo inserito a mano non ha un servizio: la correzione non si prepara da qui.",
} satisfies Source;

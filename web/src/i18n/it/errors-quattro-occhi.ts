// Errori dei «quattro occhi» (internal/engine/quattro_occhi.go, internal/api/quattro_occhi.go).
import type { Source } from "../types";

export default {
  "errors.quattro_occhi.closed": "La modifica è già stata decisa o ritirata.",
  "errors.quattro_occhi.stale": "L'oggetto è cambiato dopo che la modifica era stata preparata, quindi non vale più. Va preparata di nuovo.",
  "errors.validation.quattro_occhi.kind": "Questa modifica sensibile non esiste.",
  "errors.validation.quattro_occhi.payload": "La proposta non si riesce a leggere. Preparala di nuovo.",
} satisfies Source;

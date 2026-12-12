// Budget a tranche (internal/modules/projects/tranche.go): la quota oltre lo sbloccato e lo sblocco di una tranche.
import type { Source } from "../types";

export default {
  "errors.validation.projects.part_over_unlocked": "Con questa quota le parti arrivano a {total}, ma del budget approvato ({approved}) sono sbloccati {unlocked}: questa parte può avere al massimo {room}. Per andare oltre chiedi a chi governa il budget di sbloccare un'altra tranche.",
  "errors.validation.projects.tranche_amount": "L'importo della tranche deve essere maggiore di zero.",
  "errors.validation.projects.tranche_note": "La nota è troppo lunga (al massimo {max} caratteri).",
  "errors.validation.projects.tranche_off": "L'organizzazione non usa il budget a tranche: il budget approvato è già tutto disponibile.",
  "errors.validation.projects.tranche_no_budget": "Il progetto non ha ancora un budget approvato: non c'è niente da sbloccare.",
  "errors.validation.projects.tranche_over_approved": "Le tranche non superano il budget approvato ({approved}): già sbloccati {unlocked}, restano da sbloccare {room}.",
  "errors.validation.projects.tranche_closed": "Il progetto è chiuso o annullato: non si sbloccano altre tranche.",
} satisfies Source;

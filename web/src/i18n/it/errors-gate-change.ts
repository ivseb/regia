// Errori dei blocchi dei rilasci condivisi (internal/modules/devsecops/change_finestra.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.blackout_dates": "Un blocco ha date non valide: servono AAAA-MM-GG e la data di inizio non dopo quella di fine.",
  "errors.validation.devsecops.blackout_envs": "Al massimo 20 ambienti per blocco.",
} satisfies Source;

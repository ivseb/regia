// Errori dei modelli di change standard e del CAB (docs/change-modelli.md).
import type { Source } from "../types";

export default {
  "errors.validation.cab.condition_invalid": "La condizione non è scritta bene: usa «campo: valore», uno per riga.",
  "errors.validation.cab.condition_unknown_fact": "La condizione usa un dato che il change non ha.",
  "errors.validation.cab.window_invalid": "La finestra non è valida: scegli almeno un giorno e un orario di inizio prima di quello di fine.",
  "errors.validation.cab.model_locked": "Il modello è già stato approvato: per cambiarlo riaprilo come bozza.",
  "errors.validation.cab.revocation_not_possible": "Si può proporre la revoca solo di un modello approvato e non già in revoca.",
  "errors.validation.cab.outcome_not_allowed": "Questo punto non ammette questo esito.",
} satisfies Source;

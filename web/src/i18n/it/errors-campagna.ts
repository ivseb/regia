// Errori della campagna di demand (internal/modules/demand/campaign*.go).
import type { Source } from "../types";

export default {
  "errors.validation.campagna.year_taken": "Per l'esercizio {year} c'è già una campagna.",
  "errors.validation.campagna.field_unknown": "Il campo «{field}» non esiste o ha più valori: scegline uno a valore singolo.",
  "errors.validation.campagna.phases_required": "Serve almeno una fase.",
  "errors.validation.campagna.phase_invalid": "Ogni fase ha una chiave (lettere minuscole, cifre, trattino basso) e un nome.",
  "errors.validation.campagna.phase_unknown": "La fase «{phase}» non esiste nella campagna.",
  "errors.validation.campagna.phase_dates": "La fine di una fase non può precedere il suo inizio.",
  "errors.validation.campagna.closed": "La campagna è chiusa: non si modifica più. Per una nuova fotografia si scrive una nuova baseline.",
  "errors.validation.campagna.not_open": "La campagna non è ancora aperta.",
  "errors.validation.campagna.already_open": "La campagna è già aperta.",
  "errors.validation.campagna.close_too_early": "Si chiude dal consolidamento in poi: sposta le date delle fasi o chiedi a chi amministra l'organizzazione.",
  "errors.validation.campagna.subgroup_without_group": "Per un sottogruppo serve anche il gruppo.",
  "errors.validation.campagna.not_a_request": "{key} non è una richiesta.",
  "errors.validation.campagna.meeting_required": "Scegli la seduta.",
} satisfies Source;

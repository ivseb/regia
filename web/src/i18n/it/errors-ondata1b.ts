// Errori del ritiro e del sollecito delle approvazioni, dei dati della domanda e di «Chi approva»
// (verifica di usabilità, prima ondata: B1, G4, G5, G7, G8).
import type { Source } from "../types";

export default {
  "errors.validation.approval.role_missing": "Manca «{role}» sulla richiesta: assegnalo in Persone e ruoli prima di chiedere l'approvazione.",
  "errors.validation.approval.withdraw_subject": "Questa approvazione non si ritira da qui: usa il comando della sua pagina.",
  "errors.validation.approval.reminded_recently": "La decisione è già stata sollecitata nelle ultime ore: riprova domani.",
  "errors.validation.demand.reason_mandatory": "Scrivi perché cambia l'obbligo normativo: sposta la richiesta in graduatoria e resta nella storia.",
  "errors.validation.demand.reason_after_approval": "La richiesta è già approvata: scrivi perché cambia la stima.",
  "errors.validation.chi_approva.due_days": "La scadenza va da 0 (nessuna) a {max} giorni lavorativi.",
} satisfies Source;

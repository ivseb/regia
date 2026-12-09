// Errori dei test di sicurezza pianificati e della verifica in blocco (internal/modules/sectest, requirements/verify_sectest.go).
import type { Source } from "../types";

export default {
  "errors.validation.sectest.already_booked": "C'è già un test di questo tipo in corso per l'applicazione.",
  "errors.validation.sectest.applications_required": "Indica almeno un'applicazione da provare.",
  "errors.validation.sectest.cadence": "La cadenza non è valida: i mesi vanno da 1 a 120 e la criticità deve esistere.",
  "errors.validation.sectest.checklist_open": "La preparazione non è finita: ci sono ancora voci da spuntare.",
  "errors.validation.sectest.concluded_locked": "Il test è concluso: si può cambiare solo il collegamento al rapporto.",
  "errors.validation.sectest.external_ref_duplicate": "Un altro test usa già questo riferimento del fornitore.",
  "errors.validation.sectest.finding_app": "L'applicazione del rilievo non fa parte del test.",
  "errors.validation.sectest.kind": "Il tipo di test è pentest, DAST, revisione del codice o audit.",
  "errors.validation.sectest.kind_locked": "Il tipo si cambia solo finché il test è richiesto.",
  "errors.validation.sectest.locked": "Il test è annullato: non si modifica più.",
  "errors.validation.sectest.not_concluded": "Il test non è concluso: si verifica dall'esito di un test concluso.",
  "errors.validation.sectest.outcome": "L'esito è superato, superato con rilievi o non superato.",
  "errors.validation.sectest.outcome_failed": "Il test non è superato: non chiude nessun requisito.",
  "errors.validation.sectest.outcome_required": "Per concludere indica l'esito del test.",
  "errors.validation.sectest.version_app": "La versione indicata non appartiene all'applicazione.",
  "errors.validation.sectest.window": "La finestra di esecuzione non è valida: la fine non può precedere l'inizio.",
} satisfies Source;

// Messaggi di validazione del ritorno alla richiesta e della condizione libera senza tipo unico in «Chi approva».
import type { Source } from "../types";

export default {
  "errors.validation.ritorno.phase_unknown": "La fase «{phase}» non esiste nel processo della richiesta.",
  "errors.validation.ritorno.project_closed": "Il progetto è già chiuso o annullato.",
  "errors.validation.ritorno.not_configured": "Il ritorno alla richiesta non è configurato: nelle impostazioni del portale scegli la fase in cui la richiesta torna al business.",
  "errors.validation.ritorno.no_request": "Il progetto non ha una richiesta aperta a cui tornare.",
  "errors.validation.ritorno.request_closed": "La richiesta è già chiusa.",
  "errors.validation.ritorno.already_open": "La richiesta è già tornata al business e aspetta la sua decisione.",
  "errors.validation.ritorno.transition_missing": "Il processo non prevede il passaggio da «{from}» a «{to}»: aggiungilo come passaggio di sistema o scegli un'altra fase.",
  "errors.validation.ritorno.nothing_to_decide": "La richiesta non aspetta nessuna decisione.",
  "errors.validation.ritorno.approval_phase_missing": "Il processo della richiesta non ha la fase «Approvazione».",
  "errors.validation.ritorno.project_cannot_cancel": "Il processo del progetto non ha una fase di annullamento.",
  "errors.validation.ritorno.decision_pending": "La richiesta aspetta la decisione del business: la chiusura la decide lui dal portale.",
  "errors.validation.chi_approva.if_fact_not_common": "Regola {rule}: il dato «{fact}» non c'è in tutti gli elementi su cui si decide. Scegli tra i dati comuni.",
} satisfies Source;

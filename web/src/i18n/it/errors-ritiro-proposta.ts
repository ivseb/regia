// Errori di «Non mi serve più» (C16) e «Proponi al comitato» (C33).
import type { Source } from "../types";

export default {
  "errors.validation.report.close_already_closed": "La richiesta è già chiusa.",
  "errors.validation.report.close_withdraw_direct": "Da questa fase puoi ritirare la richiesta da solo: non serve chiedere.",
  "errors.validation.report.close_already_asked": "Hai già chiesto di chiuderla: attendi la risposta.",
  "errors.validation.report.close_answered": "La richiesta di chiusura è già stata decisa.",
  "errors.validation.report.close_not_possible": "Da questa fase la richiesta non si chiude con un passaggio: rispondi al richiedente.",
  "errors.validation.report.nudge_no_follower": "La richiesta non ha ancora chi la segue: ti avviseremo quando viene presa in carico.",
  "errors.validation.report.nudge_recent": "Hai già sollecitato nelle ultime 24 ore: riprova domani.",
  "errors.validation.governance.proposal_no_officer": "«{body}» non ha né segretario né presidente: indicalo nella configurazione dell'organo.",
  "errors.validation.governance.proposal_no_meeting": "«{body}» non ha sedute in programma: fissane una dal calendario degli organi.",
  "errors.validation.governance.proposal_open": "{body}: la richiesta è già stata proposta e attende il segretario.",
  "errors.validation.governance.proposal_closed": "La proposta è già stata trattata.",
} satisfies Source;

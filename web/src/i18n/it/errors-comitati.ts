// Messaggi dei comitati: organo preciso, correzione delle decisioni (verifica di usabilità, G9 e G11).
import type { Source } from "../types";

export default {
  "errors.validation.governance.merge_same": "Scegli un altro organo in cui riunire questo.",
  "errors.validation.governance.merge_archived": "Uno dei due organi è archiviato: si riuniscono solo organi attivi.",
  "errors.validation.governance.merge_kind": "Si riuniscono solo organi dello stesso tipo.",
  "errors.validation.approval.body_gone": "L'organo che deve decidere è archiviato o non c'è più: cambia chi approva in «Chi approva».",
  "errors.validation.chi_approva.body_gone": "Soglia {rule}, passo {step}: l'organo scelto è archiviato o non c'è più. Scegline un altro.",
  "errors.validation.chi_approva.body_ambiguous": "Soglia {rule}, passo {step}: ci sono {count} organi «{body}». Scegli quale decide.",
  "errors.validation.approval.reopen_not_decided": "Questo passo non è stato deciso: non c'è niente da correggere.",
  "errors.validation.approval.reopen_later_decided": "Dopo questa decisione ne è stata presa un'altra: la richiesta è già andata avanti e non si corregge da qui.",
  "errors.validation.approval.reopen_applied": "L'esito di questa approvazione è già stato applicato (budget o trasferimento): non si corregge da qui.",
  "errors.validation.approval.reopen_moved_on": "La richiesta è già andata avanti (ora è in «{phase}»): per riportarla indietro usa «Correggi la fase».",
  "errors.validation.approval.reopen_closed": "La richiesta di approvazione è stata ritirata o annullata: non c'è niente da correggere.",
  "errors.validation.governance.correct_status": "La seduta è {status}: non ci sono decisioni da correggere.",
  "errors.validation.governance.correct_undecided": "{key} non è ancora stato deciso: registra la decisione.",
  "errors.validation.governance.correct_same": "La decisione è la stessa: cambia l'esito, la nota o le condizioni.",
} satisfies Source;

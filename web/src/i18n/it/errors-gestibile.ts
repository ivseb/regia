// Errori dei comandi per cambiare ciò che si vede (conformità gestibile, C13-C21).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.campaign_closed_edit": "Una campagna chiusa non si modifica: aprine una nuova.",
  "errors.validation.risk.fix_reason": "Spiega perché si corregge: resta nella storia.",
  "errors.validation.risk.fix_not_sent": "Si corregge solo un invio già registrato.",
  "errors.validation.risk.fix_nothing": "Non è cambiato niente: modifica la data, il protocollo o il canale.",
  "errors.validation.risk.reopen_not_waived": "Si torna indietro solo da una notifica dichiarata non dovuta.",
  "errors.validation.problems.not_work": "Si collega un lavoro del team: task, storia, bug o epic.",
  "errors.validation.problems.already_linked": "Questo lavoro è già collegato al problema.",
  "errors.validation.problems.unlink_not_work": "Si toglie solo il collegamento a un lavoro.",
  "errors.validation.grc.evidence_auto_locked": "Un'evidenza automatica non si modifica: la rifà chi la invia.",
  "errors.validation.grc.evidence_signed_locked": "L'evidenza è già approvata e firmata: revocala e carica quella giusta.",
  "errors.validation.grc.evidence_closed_locked": "Un'evidenza respinta o revocata non si modifica: caricane una nuova.",
  "errors.validation.grc.evidence_nothing": "Non è cambiato niente.",
  "errors.validation.audit.control_has_work": { one: "{count} controllo ha già campioni, esami, richieste o rilievi: non si toglie dall'incarico.", other: "{count} controlli hanno già campioni, esami, richieste o rilievi: non si tolgono dall'incarico." },
  "errors.validation.audit.nothing_changed": "Non è cambiato niente.",
} satisfies Source;

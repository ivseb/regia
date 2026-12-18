// Azioni d'ufficio dell'amministratore (internal/engine/by_admin.go, web/src/ufficio.ts): il dialogo della
// motivazione, lo scavalcamento dei controlli di un passaggio, le valutazioni, la storia e gli avvisi.
import type { Source } from "../types";

export default {
  "ufficio.dialog.title": "Agisci d'ufficio",
  "ufficio.dialog.inPlaceOf":
    "Stai agendo d'ufficio, da amministratore, al posto di chi deve farlo — {who}. Scrivi perché: resta nella storia e chi doveva agire riceve un avviso.",
  "ufficio.dialog.generic":
    "Stai agendo d'ufficio, da amministratore, al posto di chi deve farlo. Scrivi perché: resta nella storia.",
  "ufficio.dialog.reason": "Perché agisci d'ufficio",
  "ufficio.dialog.go": "Conferma d'ufficio",
  "ufficio.dialog.cancel": "Annulla",

  "ufficio.passaggio.line": "Lo fai d'ufficio, da amministratore: i controlli non sono superati.",
  "ufficio.passaggio.warning":
    "Stai agendo d'ufficio, da amministratore: «{label}» passa oltre i controlli non superati, elencati qui sopra. La motivazione resta nella storia e arriva a chi doveva agire, se il controllo ha qualcuno a cui spetta.",
  "ufficio.passaggio.reason": "Perché fai «{label}» d'ufficio (resta nella storia)",
  "ufficio.passaggio.go": "Conferma «{label}» d'ufficio",

  "ufficio.review.banner":
    "Stai agendo d'ufficio, da amministratore, al posto di chi deve farlo — {who}. Chi doveva agire riceve un avviso.",
  "ufficio.review.whoCompile": "La compila {who}.",
  "ufficio.review.whoExam": "La esamina {who}.",
  "ufficio.review.decide":
    "Decidi d'ufficio, da amministratore, al posto del team che esamina — {who}. La motivazione è obbligatoria: resta nella storia e la legge il team.",
  "ufficio.review.decideReason": "Scrivi la motivazione: decidi d'ufficio.",

  "ufficio.history.line": "{action} d'ufficio, da amministratore, al posto di chi doveva farlo — {who}",
  "ufficio.history.lineNoWho": "{action} d'ufficio, da amministratore",
  "ufficio.history.reason": "{line}: «{reason}»",
  "ufficio.history.state":
    "ha spostato d'ufficio da {from} a {to}, oltre i controlli non superati ({gates}): «{comment}»",
  "ufficio.azione.generic": "ha agito",
  "ufficio.azione.review.answer": "ha compilato il questionario",
  "ufficio.azione.review.decide": "ha deciso l'esito",
  "ufficio.azione.review.prescription": "ha cambiato le prescrizioni",
  "ufficio.azione.review.assign": "ha assegnato una sezione",
  "ufficio.azione.element.edit_locked": "ha modificato la scheda chiusa o in approvazione",
  "ufficio.azione.field.locked": "ha modificato un dato bloccato",
  "ufficio.azione.projects.rebaseline": "ha creato una nuova baseline senza change request",
  "ufficio.azione.requirement.verify": "ha verificato il requisito",
  "ufficio.azione.exception.edit": "ha modificato la deroga",
  "ufficio.azione.devsecops.fix_decision": "ha deciso la correzione",
  "ufficio.azione.meeting.decide": "ha registrato la decisione della seduta",
  "ufficio.azione.meeting.approve_minutes": "ha approvato il verbale",
  "ufficio.azione.meeting.correct": "ha corretto la decisione della seduta",
  "ufficio.azione.evidence.validate_own": "ha validato una propria evidenza",
  "ufficio.azione.timesheet.decide_own": "ha deciso il proprio timesheet",
  "ufficio.azione.status_report.acknowledge_own": "ha preso visione del proprio stato di avanzamento",
  "ufficio.azione.portfolio.score": "ha valutato la richiesta",
  "ufficio.azione.comment.edit": "ha modificato il commento di un'altra persona",
  "ufficio.azione.access.self_review": "ha rivisto un proprio accesso",
  "ufficio.azione.config.proposal.withdraw": "ha ritirato la proposta di un'altra persona",

  "ufficio.campo.note":
    "Bloccato in questa fase (si modifica fino a «{until}»): lo cambi d'ufficio, da amministratore, e resta nella storia.",
  "ufficio.campo.notes":
    "Bloccati in questa fase: {names}. Li cambi d'ufficio, da amministratore, e resta nella storia.",

  "ufficio.notif.label": "Azioni d'ufficio dell'amministratore",
  "ufficio.notif.hint": "Quando chi amministra l'organizzazione agisce al posto tuo o del tuo team.",
  "ufficio.notif.plain":
    "{actor} ha agito d'ufficio, da amministratore, su {key}, al posto di chi doveva farlo — {who}",
  "ufficio.notif.withReason":
    "{actor} ha agito d'ufficio, da amministratore, su {key}, al posto di chi doveva farlo — {who}: «{reason}»",
  "ufficio.notif.review_answer":
    "{actor} ha compilato d'ufficio, da amministratore, il questionario di {key}, al posto di chi doveva farlo — {who}",
  "ufficio.notif.review_decide":
    "{actor} ha deciso d'ufficio, da amministratore, l'esito di {key}, al posto di chi doveva farlo — {who}: «{reason}»",
  "ufficio.notif.review_prescription":
    "{actor} ha cambiato d'ufficio, da amministratore, le prescrizioni di {key}, al posto di chi doveva farlo — {who}",
  "ufficio.notif.review_assign":
    "{actor} ha assegnato d'ufficio, da amministratore, una sezione di {key}, al posto di chi doveva farlo — {who}",
  "ufficio.notif.gate_override":
    "{actor} ha portato d'ufficio, da amministratore, {key} oltre i controlli non superati: «{reason}»",
  "ufficio.notif.field_locked": "{actor} ha modificato d'ufficio, da amministratore, un dato bloccato di {key}",
} satisfies Source;

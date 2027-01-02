// Azioni d'ufficio dell'amministratore (internal/engine/config/by_admin.go, web/src/lib/byAdmin.ts): il dialogo della
// motivazione, lo scavalcamento dei controlli di un passaggio, le valutazioni, la storia e gli avvisi.
import type { Source } from "../types";

export default {
  "byAdmin.dialog.title": "Agisci d'ufficio",
  "byAdmin.dialog.inPlaceOf":
    "Stai agendo d'ufficio, da amministratore, al posto di chi deve farlo — {who}. Scrivi perché: resta nella storia e chi doveva agire riceve un avviso.",
  "byAdmin.dialog.generic":
    "Stai agendo d'ufficio, da amministratore, al posto di chi deve farlo. Scrivi perché: resta nella storia.",
  "byAdmin.dialog.discoveryChange":
    "Questa Discovery è di {who} e tu non vi partecipi. Per modificarla scrivi perché: te lo chiedo una volta sola e resta nel registro. Per leggerla non serve.",
  "byAdmin.dialog.reason": "Perché agisci d'ufficio",
  "byAdmin.dialog.go": "Conferma d'ufficio",
  "byAdmin.dialog.cancel": "Annulla",

  "byAdmin.passaggio.line": "Lo fai d'ufficio, da amministratore: i controlli non sono superati.",
  "byAdmin.passaggio.warning":
    "Stai agendo d'ufficio, da amministratore: «{label}» passa oltre i controlli non superati, elencati qui sopra. La motivazione resta nella storia e arriva a chi doveva agire, se il controllo ha qualcuno a cui spetta.",
  "byAdmin.passaggio.reason": "Perché fai «{label}» d'ufficio (resta nella storia)",
  "byAdmin.passaggio.go": "Conferma «{label}» d'ufficio",

  "byAdmin.review.banner":
    "Stai agendo d'ufficio, da amministratore, al posto di chi deve farlo — {who}. Chi doveva agire riceve un avviso.",
  "byAdmin.review.whoCompile": "La compila {who}.",
  "byAdmin.review.whoExam": "La esamina {who}.",
  "byAdmin.review.decide":
    "Decidi d'ufficio, da amministratore, al posto del team che esamina — {who}. La motivazione è obbligatoria: resta nella storia e la legge il team.",
  "byAdmin.review.decideReason": "Scrivi la motivazione: decidi d'ufficio.",

  "byAdmin.history.line": "{action} d'ufficio, da amministratore, al posto di chi doveva farlo — {who}",
  "byAdmin.history.lineNoWho": "{action} d'ufficio, da amministratore",
  "byAdmin.history.reason": "{line}: «{reason}»",
  "byAdmin.history.state":
    "ha spostato d'ufficio da {from} a {to}, oltre i controlli non superati ({gates}): «{comment}»",
  "byAdmin.azione.confidential.read": "ha aperto la richiesta riservata",
  "byAdmin.azione.role.separation": "ha assegnato ruoli incompatibili",
  "byAdmin.azione.generic": "ha agito",
  "byAdmin.azione.review.answer": "ha compilato il questionario",
  "byAdmin.azione.review.decide": "ha deciso l'esito",
  "byAdmin.azione.review.prescription": "ha cambiato le prescrizioni",
  "byAdmin.azione.review.assign": "ha assegnato una sezione",
  "byAdmin.azione.element.edit_locked": "ha modificato la scheda chiusa o in approvazione",
  "byAdmin.azione.field.locked": "ha modificato un dato bloccato",
  "byAdmin.azione.projects.rebaseline": "ha creato una nuova baseline senza change request",
  "byAdmin.azione.requirement.verify": "ha verificato il requisito",
  "byAdmin.azione.requirement.verify_bulk": "ha verificato i requisiti in blocco",
  "byAdmin.azione.exception.edit": "ha modificato la deroga",
  "byAdmin.azione.devsecops.fix_decision": "ha deciso la correzione",
  "byAdmin.azione.security.answer": "ha risposto alla sicurezza",
  "byAdmin.azione.meeting.decide": "ha registrato la decisione della seduta",
  "byAdmin.azione.meeting.approve_minutes": "ha approvato il verbale",
  "byAdmin.azione.meeting.correct": "ha corretto la decisione della seduta",
  "byAdmin.azione.evidence.validate_own": "ha validato una propria evidenza",
  "byAdmin.azione.timesheet.decide_own": "ha deciso il proprio timesheet",
  "byAdmin.azione.status_report.acknowledge_own": "ha preso visione del proprio stato di avanzamento",
  "byAdmin.azione.portfolio.score": "ha valutato la richiesta",
  "byAdmin.azione.comment.edit": "ha modificato il commento di un'altra persona",
  "byAdmin.azione.access.self_review": "ha rivisto un proprio accesso",
  "byAdmin.azione.config.proposal.withdraw": "ha ritirato la proposta di un'altra persona",

  "byAdmin.campo.note":
    "Bloccato in questa fase (si modifica fino a «{until}»): lo cambi d'ufficio, da amministratore, e resta nella storia.",
  "byAdmin.campo.notes":
    "Bloccati in questa fase: {names}. Li cambi d'ufficio, da amministratore, e resta nella storia.",

  "byAdmin.notif.label": "Azioni d'ufficio dell'amministratore",
  "byAdmin.notif.hint": "Quando chi amministra l'organizzazione agisce al posto tuo o del tuo team.",
  "byAdmin.notif.plain":
    "{actor} ha agito d'ufficio, da amministratore, su {key}, al posto di chi doveva farlo — {who}",
  "byAdmin.notif.withReason":
    "{actor} ha agito d'ufficio, da amministratore, su {key}, al posto di chi doveva farlo — {who}: «{reason}»",
  "byAdmin.notif.review_answer":
    "{actor} ha compilato d'ufficio, da amministratore, il questionario di {key}, al posto di chi doveva farlo — {who}",
  "byAdmin.notif.review_decide":
    "{actor} ha deciso d'ufficio, da amministratore, l'esito di {key}, al posto di chi doveva farlo — {who}: «{reason}»",
  "byAdmin.notif.review_prescription":
    "{actor} ha cambiato d'ufficio, da amministratore, le prescrizioni di {key}, al posto di chi doveva farlo — {who}",
  "byAdmin.notif.review_assign":
    "{actor} ha assegnato d'ufficio, da amministratore, una sezione di {key}, al posto di chi doveva farlo — {who}",
  "byAdmin.notif.gate_override":
    "{actor} ha portato d'ufficio, da amministratore, {key} oltre i controlli non superati: «{reason}»",
  "byAdmin.notif.field_locked": "{actor} ha modificato d'ufficio, da amministratore, un dato bloccato di {key}",
  "byAdmin.azione.security.closure": "ha confermato una propria dichiarazione",
} satisfies Source;

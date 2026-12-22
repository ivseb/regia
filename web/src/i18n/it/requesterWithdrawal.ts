// «Non mi serve più» nella pagina della richiesta del portale e la risposta di chi la segue
// (web/src/pages/portal/Portal.tsx, web/src/pages/todo/TodoSections.tsx).
import type { Source } from "../types";

export default {
  "requesterWithdrawal.button": "Non mi serve più",
  "requesterWithdrawal.now.title": "Ritirare la richiesta",
  "requesterWithdrawal.now.what":
    "La richiesta finisce in «{to}»: nessuno la lavora più. Se cambi idea la puoi riprendere: torna in Bozza e la devi inviare di nuovo a mano.",
  "requesterWithdrawal.now.why": "Perché la ritiri? (facoltativo)",
  "requesterWithdrawal.now.whyRequired": "Perché la ritiri?",
  "requesterWithdrawal.now.confirm": "Ritira la richiesta",
  "requesterWithdrawal.cancel": "Annulla",
  "requesterWithdrawal.ask.title": "Chiedere di chiudere la richiesta",
  "requesterWithdrawal.ask.what":
    "Ora la richiesta è in lavorazione e non puoi ritirarla da solo: la chiude {who}. Scrivi perché non ti serve più; {who} riceve un avviso e una cosa da fare, e decide se chiuderla o risponderti.",
  "requesterWithdrawal.ask.why": "Perché non ti serve più?",
  "requesterWithdrawal.ask.confirm": "Chiedi di chiuderla",
  "requesterWithdrawal.pending": "Hai chiesto di chiuderla il {when} — la decide {who}.",
  "requesterWithdrawal.pendingReason": "Il tuo motivo: «{reason}»",
  "requesterWithdrawal.declined": "{who} non l'ha chiusa. La risposta: «{note}»",
  "requesterWithdrawal.declinedNoBy": "Non è stata chiusa. La risposta: «{note}»",
  "requesterWithdrawal.resume.what":
    "La richiesta torna in Bozza: nessuno la lavora finché non la invii di nuovo a mano.",
  "requesterWithdrawal.resume.confirm": "Sì, riprendila",
  // Voce del «Da fare» di chi decide.
  "requesterWithdrawal.todo.kind": "Il richiedente chiede di chiuderla",
  "requesterWithdrawal.todo.close": "Chiudi la richiesta",
  "requesterWithdrawal.todo.closeTitle": "Chiudere la richiesta {key}",
  "requesterWithdrawal.todo.closeWhat":
    "La richiesta finisce in «Ritirata» con il motivo del richiedente. Puoi aggiungere una nota per lui (facoltativa).",
  "requesterWithdrawal.todo.note": "Nota per il richiedente",
  "requesterWithdrawal.todo.reply": "Rispondi senza chiuderla",
  "requesterWithdrawal.todo.replyTitle": "Rispondere al richiedente",
  "requesterWithdrawal.todo.replyWhat":
    "La richiesta resta com'è. Scrivi perché non la chiudi: lo legge il richiedente nella pagina della sua richiesta.",
  "requesterWithdrawal.todo.replySend": "Invia la risposta",
  "requesterWithdrawal.todo.noClose":
    "Da questa fase la richiesta non si chiude con un passaggio: puoi rispondere al richiedente.",
  "requesterWithdrawal.todo.done": "Fatto: {key}.",
  "requesterWithdrawal.notif.closeRequested":
    "{actor} chiede di chiudere <b>{key}</b>: non gli serve più. La decidi tu: «{quote}»",
  "requesterWithdrawal.notif.closeClosed": "{actor} ha chiuso <b>{key}</b>, come avevi chiesto",
  "requesterWithdrawal.notif.closeDeclined": "{actor} non chiude <b>{key}</b>: «{quote}»",
} satisfies Source;

// «Non mi serve più» nella pagina della richiesta del portale e la risposta di chi la segue
// (web/src/pages/Portal.tsx, web/src/pages/DaFareSezioni.tsx). Verifica di usabilità, C16 e C17.
import type { Source } from "../types";

export default {
  "ritiroRichiedente.button": "Non mi serve più",
  "ritiroRichiedente.now.title": "Ritirare la richiesta",
  "ritiroRichiedente.now.what":
    "La richiesta finisce in «{to}»: nessuno la lavora più. Se cambi idea la puoi riprendere: torna in Bozza e la devi inviare di nuovo a mano.",
  "ritiroRichiedente.now.why": "Perché la ritiri? (facoltativo)",
  "ritiroRichiedente.now.whyRequired": "Perché la ritiri?",
  "ritiroRichiedente.now.confirm": "Ritira la richiesta",
  "ritiroRichiedente.cancel": "Annulla",
  "ritiroRichiedente.ask.title": "Chiedere di chiudere la richiesta",
  "ritiroRichiedente.ask.what":
    "Ora la richiesta è in lavorazione e non puoi ritirarla da solo: la chiude {who}. Scrivi perché non ti serve più; {who} riceve un avviso e una cosa da fare, e decide se chiuderla o risponderti.",
  "ritiroRichiedente.ask.why": "Perché non ti serve più?",
  "ritiroRichiedente.ask.confirm": "Chiedi di chiuderla",
  "ritiroRichiedente.pending": "Hai chiesto di chiuderla il {when} — la decide {who}.",
  "ritiroRichiedente.pendingReason": "Il tuo motivo: «{reason}»",
  "ritiroRichiedente.declined": "{who} non l'ha chiusa. La risposta: «{note}»",
  "ritiroRichiedente.declinedNoBy": "Non è stata chiusa. La risposta: «{note}»",
  "ritiroRichiedente.resume.what":
    "La richiesta torna in Bozza: nessuno la lavora finché non la invii di nuovo a mano.",
  "ritiroRichiedente.resume.confirm": "Sì, riprendila",
  // Voce del «Da fare» di chi decide.
  "ritiroRichiedente.todo.kind": "Il richiedente chiede di chiuderla",
  "ritiroRichiedente.todo.close": "Chiudi la richiesta",
  "ritiroRichiedente.todo.closeTitle": "Chiudere la richiesta {key}",
  "ritiroRichiedente.todo.closeWhat":
    "La richiesta finisce in «Ritirata» con il motivo del richiedente. Puoi aggiungere una nota per lui (facoltativa).",
  "ritiroRichiedente.todo.note": "Nota per il richiedente",
  "ritiroRichiedente.todo.reply": "Rispondi senza chiuderla",
  "ritiroRichiedente.todo.replyTitle": "Rispondere al richiedente",
  "ritiroRichiedente.todo.replyWhat":
    "La richiesta resta com'è. Scrivi perché non la chiudi: lo legge il richiedente nella pagina della sua richiesta.",
  "ritiroRichiedente.todo.replySend": "Invia la risposta",
  "ritiroRichiedente.todo.noClose":
    "Da questa fase la richiesta non si chiude con un passaggio: puoi rispondere al richiedente.",
  "ritiroRichiedente.todo.done": "Fatto: {key}.",
  "ritiroRichiedente.notif.closeRequested":
    "{actor} chiede di chiudere <b>{key}</b>: non gli serve più. La decidi tu: «{quote}»",
  "ritiroRichiedente.notif.closeClosed": "{actor} ha chiuso <b>{key}</b>, come avevi chiesto",
  "ritiroRichiedente.notif.closeDeclined": "{actor} non chiude <b>{key}</b>: «{quote}»",
} satisfies Source;

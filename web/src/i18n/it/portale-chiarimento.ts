// Portale del richiedente, verifica di usabilità (C2, C7, C11, C12, C13, C15, B1, B2, B7, B10): le domande di chi segue
// la richiesta con il campo per rispondere, la risposta al rimando in bozza, cosa ti chiederemo, le date dei passi,
// i contatti di chi la segue, «Correggi» e «Segnala una correzione», la richiesta che si segue da Regia.
import type { Source } from "../types";

export default {
  // Avvisi
  "portale.chiarimento.notif.asked": "{actor} ti chiede un chiarimento su <b>{key}</b>: «{quote}»",
  "portale.chiarimento.notif.answered": "{actor} ha risposto alla tua domanda su <b>{key}</b>: «{quote}»",
  "portale.chiarimento.notif.returnAnswered":
    "{actor} ha risposto a quello che avevi chiesto su <b>{key}</b>: «{quote}»",
  "portale.chiarimento.notif.corrected": "{actor} ha corretto <b>{key}</b> dopo averla inviata",

  // Home: bozze in un solo elenco, domande in evidenza
  "portale.home.choose": "Di cosa hai bisogno?",
  "portale.home.draftRequest": "Richiesta {key} da inviare",
  "portale.home.askedTag": "Ti hanno fatto una domanda",
  "portale.home.answer": "Rispondi",
  "portale.home.answerNamed": "Rispondi alla domanda su {title}",
  "portale.home.myRole": "il tuo ruolo: {role}",

  // Domande di chi segue la richiesta
  "portale.chiarimento.open.title": { one: "Ti hanno chiesto un chiarimento", other: "Ti hanno fatto {count} domande" },
  "portale.chiarimento.open.by": "{name}, {when}",
  "portale.chiarimento.open.byNobody": "Chi segue la richiesta, {when}",
  "portale.chiarimento.open.to": "La risposta arriva a {name}.",
  "portale.chiarimento.open.toTeam": "La risposta arriva a chi segue la richiesta.",
  "portale.chiarimento.open.label": "La tua risposta",
  "portale.chiarimento.open.send": "Rispondi",
  "portale.chiarimento.open.readOnly": "Aspetta la risposta di chi ha aperto la richiesta.",
  "portale.chiarimento.history.title": "Domande e risposte",
  "portale.chiarimento.history.asked": "Domanda di {name}, {when}",
  "portale.chiarimento.history.askedNobody": "Domanda, {when}",
  "portale.chiarimento.history.returned": "Rimandata indietro da {name}, {when}",
  "portale.chiarimento.history.returnedNobody": "Rimandata indietro, {when}",
  "portale.chiarimento.history.answer": "Risposta di {name}, {when}",
  "portale.chiarimento.history.answerNobody": "Risposta, {when}",

  // Risposta al rimando in bozza
  "portale.chiarimento.return.title": "Rispondi per reinviarla",
  "portale.chiarimento.return.hint":
    "Scrivi cosa hai cambiato o rispondi alla domanda qui sopra: la legge chi te l'ha rimandata. La domanda e la tua risposta restano sulla richiesta.",
  "portale.chiarimento.return.label": "La tua risposta (obbligatoria)",
  "portale.chiarimento.return.send": "Rispondi e reinvia",
  "portale.chiarimento.return.needed": "Scrivi la risposta per poter reinviare la richiesta.",

  // Cosa ti chiederemo
  "portale.chiarimento.docs.title": "Cosa ti chiederemo",
  "portale.chiarimento.docs.intro":
    "I documenti del progetto di questa richiesta che scrivi o approvi, e a che punto sono.",
  "portale.chiarimento.docs.phase": "fase «{phase}»",
  "portale.chiarimento.docs.role.author": "Lo scrivi tu",
  "portale.chiarimento.docs.role.approver": "Lo approvi tu",
  "portale.chiarimento.docs.role.both": "Lo scrivi e lo approvi tu",
  "portale.chiarimento.docs.status.toWrite": "Da scrivere",
  "portale.chiarimento.docs.status.notReady": "Non ancora pronto: lo leggerai quando sarà scritto",
  "portale.chiarimento.docs.status.inReview": "In revisione",
  "portale.chiarimento.docs.status.toApprove": "Da approvare",
  "portale.chiarimento.docs.status.approved": "Approvato",
  "portale.chiarimento.docs.open": "Apri",
  "portale.chiarimento.docs.openNamed": "Apri il documento: {name}",

  // Prossimo passo e date dei passi
  "portale.chiarimento.nextAsk": "Cosa serve da te",
  "portale.chiarimento.path.since": { one: "da {count} giorno", other: "da {count} giorni" },
  "portale.chiarimento.path.today": "da oggi",

  // Chi la segue
  "portale.chiarimento.followers.group": "Gruppo. Puoi rivolgerti a:",
  "portale.chiarimento.followers.write": "Scrivi a {name}",
  "portale.chiarimento.followers.noEmail": "indirizzo non indicato",

  // Sola lettura (sponsor, referente) e richiesta che si segue da Regia
  "portale.chiarimento.readOnly":
    "La segui come {role}: la leggi qui, la modifica e le risposte spettano a chi l'ha aperta.",
  "portale.chiarimento.fromRegia.title": "Questa richiesta la segui da Regia",
  "portale.chiarimento.fromRegia.text":
    "Non è una richiesta del portale: la trovi, con tutti i suoi dati, nella pagina di Regia.",
  "portale.chiarimento.fromRegia.open": "Apri {key} in Regia",

  // Correggere dopo l'invio
  "portale.correggi.button": "Correggi la richiesta",
  "portale.correggi.hint": "Non è ancora stata presa in carico: puoi correggerla. Chi la segue riceve un avviso.",
  "portale.correggi.title": "Correggi la richiesta",
  "portale.correggi.intro":
    "Il modulo è già compilato con quello che avevi inviato. Cambia quello che serve e salva: la richiesta resta inviata e chi la segue riceve un avviso della correzione.",
  "portale.correggi.save": "Salva la correzione",
  "portale.correggi.saved": "Correzione salvata: chi la segue è stato avvisato.",
  "portale.correggi.signal.open": "Segnala una correzione",
  "portale.correggi.signal.hint":
    "Dopo l'invio la richiesta non si modifica più da qui. Scrivi che cosa va corretto: lo legge chi la segue e la corregge per te.",
  "portale.correggi.signal.label": "Che cosa va corretto",
  "portale.correggi.signal.send": "Invia la segnalazione",
  "portale.correggi.signal.cancel": "Annulla",
  "portale.correggi.signal.head": "Segnalo una correzione:",
  "portale.correggi.signal.sent": "Segnalazione inviata: chi la segue la legge nei commenti.",

  // Chiedi un chiarimento (pagina di Regia di chi segue la richiesta)
  "portale.chiedi.title": "Chiarimenti al richiedente",
  "portale.chiedi.teaser":
    "Hai un dubbio sulla richiesta? Chiedilo a {who}: risponde dal portale e ti arriva l'avviso.",
  "portale.chiedi.open": "Chiedi un chiarimento",
  "portale.chiedi.label": "Che cosa vuoi chiedere",
  "portale.chiedi.hint":
    "La domanda arriva a {who}, che la trova in cima alla pagina della richiesta nel portale. La richiesta resta nella fase in cui è.",
  "portale.chiedi.send": "Invia la domanda",
  "portale.chiedi.cancel": "Annulla",
  "portale.chiedi.waiting": "Senza risposta",
  "portale.chiedi.asked": "Chiesto a {who}, {when}",
  "portale.chiedi.answered": "{name} ha risposto, {when}",
  "portale.chiedi.returned": "Rimandata indietro, {when}",
  "portale.chiedi.noRequester": "il richiedente",
} satisfies Source;

// Portale del richiedente: le domande di chi segue
// la richiesta con il campo per rispondere, la risposta al rimando in bozza, cosa ti chiederemo, le date dei passi,
// i contatti di chi la segue, «Correggi» e «Segnala una correzione», la richiesta che si segue da Regia.
import type { Source } from "../types";

export default {
  // Avvisi
  "portal.chiarimento.notif.asked": "{actor} ti chiede un chiarimento su <b>{key}</b>: «{quote}»",
  "portal.chiarimento.notif.answered": "{actor} ha risposto alla tua domanda su <b>{key}</b>: «{quote}»",
  "portal.chiarimento.notif.returnAnswered":
    "{actor} ha risposto a quello che avevi chiesto su <b>{key}</b>: «{quote}»",
  "portal.chiarimento.notif.corrected": "{actor} ha corretto <b>{key}</b> dopo averla inviata",

  // Home: bozze in un solo elenco, domande in evidenza
  "portal.home.choose": "Di cosa hai bisogno?",
  "portal.home.draftRequest": "Richiesta {key} da inviare",
  "portal.home.askedTag": "Ti hanno fatto una domanda",
  "portal.home.answer": "Rispondi",
  "portal.home.answerNamed": "Rispondi alla domanda su {title}",
  "portal.home.answerTo": "Rispondi a: {question}",
  "portal.home.questions": "Domande per te",
  "portal.home.myRole": "il tuo ruolo: {role}",

  // Domande di chi segue la richiesta
  "portal.chiarimento.open.title": { one: "Ti hanno chiesto un chiarimento", other: "Ti hanno fatto {count} domande" },
  "portal.chiarimento.open.by": "{name}, {when}",
  "portal.chiarimento.open.byNobody": "Chi segue la richiesta, {when}",
  "portal.chiarimento.open.to": "La risposta arriva a {name}.",
  "portal.chiarimento.open.toTeam": "La risposta arriva a chi segue la richiesta.",
  "portal.chiarimento.open.label": "La tua risposta",
  "portal.chiarimento.open.send": "Rispondi",
  "portal.chiarimento.open.readOnly": "Aspetta la risposta di chi ha aperto la richiesta.",
  "portal.chiarimento.open.sent": "La tua risposta è arrivata a {name}.",
  "portal.chiarimento.open.sentNobody": "La tua risposta è registrata.",
  "portal.chiarimento.open.onlyQuestions": "Non è fra le tue richieste: qui trovi solo quello che ti chiedono.",
  "portal.chiarimento.history.title": "Domande e risposte",
  "portal.chiarimento.history.asked": "Domanda di {name}, {when}",
  "portal.chiarimento.history.askedNobody": "Domanda, {when}",
  "portal.chiarimento.history.returned": "Rimandata indietro da {name}, {when}",
  "portal.chiarimento.history.returnedNobody": "Rimandata indietro, {when}",
  "portal.chiarimento.history.answer": "Risposta di {name}, {when}",
  "portal.chiarimento.history.answerNobody": "Risposta, {when}",

  // Risposta al rimando in bozza
  "portal.chiarimento.return.title": "Rispondi per reinviarla",
  "portal.chiarimento.return.hint":
    "Scrivi cosa hai cambiato o rispondi alla domanda qui sopra: la legge chi te l'ha rimandata. La domanda e la tua risposta restano sulla richiesta.",
  "portal.chiarimento.return.label": "La tua risposta (obbligatoria)",
  "portal.chiarimento.return.send": "Rispondi e reinvia",
  "portal.chiarimento.return.needed": "Scrivi la risposta per poter reinviare la richiesta.",

  // Cosa ti chiederemo
  "portal.chiarimento.docs.title": "Cosa ti chiederemo",
  "portal.chiarimento.docs.intro":
    "I documenti del progetto di questa richiesta che scrivi o approvi, e a che punto sono.",
  "portal.chiarimento.docs.phase": "fase «{phase}»",
  "portal.chiarimento.docs.role.author": "Lo scrivi tu",
  "portal.chiarimento.docs.role.approver": "Lo approvi tu",
  "portal.chiarimento.docs.role.both": "Lo scrivi e lo approvi tu",
  "portal.chiarimento.docs.status.toWrite": "Da scrivere",
  "portal.chiarimento.docs.status.notReady": "Non ancora pronto: lo leggerai quando sarà scritto",
  "portal.chiarimento.docs.status.inReview": "In revisione",
  "portal.chiarimento.docs.status.toApprove": "Da approvare",
  "portal.chiarimento.docs.status.approved": "Approvato",
  "portal.chiarimento.docs.open": "Apri",
  "portal.chiarimento.docs.openNamed": "Apri il documento: {name}",

  // Prossimo passo e date dei passi
  "portal.chiarimento.nextAsk": "Cosa serve da te",
  "portal.chiarimento.path.since": { one: "da {count} giorno", other: "da {count} giorni" },
  "portal.chiarimento.path.today": "da oggi",

  // Chi la segue
  "portal.chiarimento.followers.group": "Gruppo. Puoi rivolgerti a:",
  "portal.chiarimento.followers.write": "Scrivi a {name}",
  "portal.chiarimento.followers.noEmail": "indirizzo non indicato",

  // Sola lettura (sponsor, referente) e richiesta che si segue da Regia
  "portal.chiarimento.readOnly": "La segui come {role}: la leggi qui, la modifica spetta a chi l'ha aperta.",
  "portal.chiarimento.fromRegia.title": "Questa richiesta la segui da Regia",
  "portal.chiarimento.fromRegia.text":
    "Non è una richiesta del portale: la trovi, con tutti i suoi dati, nella pagina di Regia.",
  "portal.chiarimento.fromRegia.open": "Apri {key} in Regia",

  // Correggere dopo l'invio
  "portal.fix.button": "Correggi la richiesta",
  "portal.fix.hint": "Non è ancora stata presa in carico: puoi correggerla. Chi la segue riceve un avviso.",
  "portal.fix.title": "Correggi la richiesta",
  "portal.fix.intro":
    "Il modulo è già compilato con quello che avevi inviato. Cambia quello che serve e salva: la richiesta resta inviata e chi la segue riceve un avviso della correzione.",
  "portal.fix.save": "Salva la correzione",
  "portal.fix.saved": "Correzione salvata: chi la segue è stato avvisato.",
  "portal.fix.signal.open": "Segnala una correzione",
  "portal.fix.signal.hint":
    "Dopo l'invio la richiesta non si modifica più da qui. Scrivi che cosa va corretto: lo legge chi la segue e la corregge per te.",
  "portal.fix.signal.label": "Che cosa va corretto",
  "portal.fix.signal.send": "Invia la segnalazione",
  "portal.fix.signal.cancel": "Annulla",
  "portal.fix.signal.head": "Segnalo una correzione:",
  "portal.fix.signal.sent": "Segnalazione inviata: chi la segue la legge nei commenti.",

  // Chiedi un chiarimento (pagina di Regia di chi segue la richiesta)
  "portal.chiedi.title": "Chiarimenti al richiedente",
  "portal.chiedi.teaser": "Hai un dubbio sulla richiesta? Chiedilo a {who}: risponde dal portale e ti arriva l'avviso.",
  "portal.chiedi.open": "Chiedi un chiarimento",
  "portal.chiedi.label": "Che cosa vuoi chiedere",
  "portal.chiedi.hint":
    "La domanda arriva a {who}, che la trova in cima alla pagina della richiesta nel portale. La richiesta resta nella fase in cui è.",
  "portal.chiedi.send": "Invia la domanda",
  "portal.chiedi.cancel": "Annulla",
  "portal.chiedi.waiting": "Senza risposta",
  "portal.chiedi.asked": "Chiesto a {who}, {when}",
  "portal.chiedi.answered": "{name} ha risposto, {when}",
  "portal.chiedi.returned": "Rimandata indietro, {when}",
  "portal.chiedi.noRequester": "il richiedente",
} satisfies Source;

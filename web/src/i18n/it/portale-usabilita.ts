// Portale del richiedente, verifica di usabilità (10/12): fasi in parole da richiedente, come è finita una richiesta,
// cosa è stato consegnato, allegati nel modulo, riepilogo con «dopo l'invio», notifiche raggruppate.
import type { Source } from "../types";

export default {
  // Nomi delle fasi per chi chiede (il processo le chiama «Triage» e «Prioritizzazione»).
  "portale.fase.triage": "Prima lettura",
  "portale.fase.prioritizzazione": "In graduatoria",

  // Come è finita.
  "portale.esito.in": "{phase} in «{from}» il {when}.",
  "portale.esito.noFrom": "{phase} il {when}.",
  "portale.esito.reason": "Motivo",
  "portale.esito.continues": "Continua in {key}",
  "portale.esito.continuesTitle": "Continua in {key}: {title}",
  "portale.esito.stoppedHere": "qui si è fermata",
  "portale.consegnato.title": "Cosa è stato consegnato",
  "portale.consegnato.project": "Progetto",
  "portale.consegnato.release": "Rilascio",
  "portale.consegnato.releaseDate": "{version}, in produzione dal {when}",
  "portale.consegnato.releaseNoDate": "{version}",
  "portale.consegnato.noRelease": "nessun rilascio in produzione registrato",

  // Modulo «Nuova richiesta».
  "portale.nuova.stepOf": "Passo {n} di {total}: {name}",
  "portale.nuova.driverExamples": "Esempi per ogni motivo",
  "portale.nuova.driverHint.strategic":
    "serve a un obiettivo dell'azienda, per esempio aprire un nuovo servizio o un nuovo mercato.",
  "portale.nuova.driverHint.regulatory":
    "lo chiede una legge, un regolamento o un'autorità, di solito con una scadenza.",
  "portale.nuova.driverHint.operational":
    "oggi il lavoro si inceppa o si fa a mano, e serve per continuare a lavorare.",
  "portale.nuova.driverHint.efficiency": "fare lo stesso lavoro con meno tempo o meno costi.",
  "portale.nuova.driverHint.risk": "evita un guasto, un problema di sicurezza o un danno.",
  "portale.nuova.files.title": "Allegati",
  "portale.nuova.files.optional": "facoltativi",
  "portale.nuova.files.hint":
    "Documenti, schemi o schermate che aiutano a capire il bisogno. Restano nella bozza e diventano allegati della richiesta quando la invii (al massimo {max} file).",
  "portale.nuova.files.add": "Aggiungi un file",
  "portale.nuova.files.none": "Nessun allegato.",
  "portale.nuova.files.remove": "Togli",
  "portale.nuova.files.removeNamed": "Togli l'allegato {name}",
  "portale.nuova.files.uploading": "Carico {name}…",
  "portale.nuova.files.full": "Hai raggiunto il massimo di {max} file.",
  "portale.nuova.optionalEmpty": "facoltativo, non indicato",
  "portale.nuova.after.title": "Dopo l'invio",
  "portale.nuova.after.read":
    "La richiesta arriva a chi la segue: la legge, controlla che sia completa e ti scrive qui se serve altro.",
  "portale.nuova.after.follow":
    "Ne segui lo stato nella pagina della richiesta: a ogni passo ti arriva anche una notifica.",
  "portale.nuova.after.fix":
    "Finché non è presa in carico puoi correggerla; dopo puoi segnalare a chi la segue che cosa va corretto.",

  // Notifiche del portale.
  "portale.notif.movedMany": {
    one: "{count} richiesta è passata in «{to}»",
    other: "{count} richieste sono passate in «{to}»",
  },
  "portale.notif.last": "ultimo:",
  "portale.notif.firma": "<b>Aspetta la tua decisione:</b> {key} «{title}»",
  "portale.home.showAll": "Mostra tutte ({count})",
  "portale.home.showFewer": "Mostra meno",
  "portale.home.showClosed": "Mostra le chiuse ({count})",
  "portale.home.hideClosed": "Nascondi le chiuse",
  "portale.home.noneOpen": "Nessuna richiesta aperta.",

  // «Sollecita» (C7).
  "portale.sollecita.button": "Sollecita",
  "portale.sollecita.title": "Sollecita chi la segue",
  "portale.sollecita.what":
    "Mandi un avviso a {who}: ricorda che aspetti una risposta. Si può fare una volta al giorno.",
  "portale.sollecita.message": "Messaggio (facoltativo)",
  "portale.sollecita.confirm": "Manda il sollecito",
  "portale.sollecita.done": "Hai sollecitato {when}: potrai farlo di nuovo domani.",
  "portale.notif.nudge": "<b>{actor}</b> aspetta una risposta su <b>{key}</b>: «{quote}»",
  "portale.notif.nudgeNoNote": "<b>{actor}</b> aspetta una risposta su <b>{key}</b>.",
} satisfies Source;

// Portale del richiedente: fasi in parole da richiedente, come è finita una richiesta,
// cosa è stato consegnato, allegati nel modulo, riepilogo con «dopo l'invio», notifiche raggruppate.
import type { Source } from "../types";

export default {
  // Nomi delle fasi per chi chiede (il processo le chiama «Triage» e «Prioritizzazione»).
  "portal.fase.triage": "Prima lettura",
  "portal.fase.prioritizzazione": "In graduatoria",

  // Come è finita.
  "portal.esito.in": "{phase} in «{from}» il {when}.",
  "portal.esito.noFrom": "{phase} il {when}.",
  "portal.esito.reason": "Motivo",
  "portal.esito.continues": "Continua in {key}",
  "portal.esito.continuesTitle": "Continua in {key}: {title}",
  "portal.esito.stoppedHere": "qui si è fermata",
  "portal.consegnato.title": "Cosa è stato consegnato",
  "portal.consegnato.project": "Progetto",
  "portal.consegnato.release": "Rilascio",
  "portal.consegnato.releaseDate": "{version}, in produzione dal {when}",
  "portal.consegnato.releaseNoDate": "{version}",
  "portal.consegnato.noRelease": "nessun rilascio in produzione registrato",

  // Modulo «Nuova richiesta».
  "portal.nuova.stepOf": "Passo {n} di {total}: {name}",
  "portal.nuova.driverExamples": "Esempi per ogni motivo",
  "portal.nuova.driverHint.strategic":
    "serve a un obiettivo dell'azienda, per esempio aprire un nuovo servizio o un nuovo mercato.",
  "portal.nuova.driverHint.regulatory":
    "lo chiede una legge, un regolamento o un'autorità, di solito con una scadenza.",
  "portal.nuova.driverHint.operational": "oggi il lavoro si inceppa o si fa a mano, e serve per continuare a lavorare.",
  "portal.nuova.driverHint.efficiency": "fare lo stesso lavoro con meno tempo o meno costi.",
  "portal.nuova.driverHint.risk": "evita un guasto, un problema di sicurezza o un danno.",
  "portal.nuova.files.title": "Allegati",
  "portal.nuova.files.optional": "facoltativi",
  "portal.nuova.files.hint":
    "Documenti, schemi o schermate che aiutano a capire il bisogno. Restano nella bozza e diventano allegati della richiesta quando la invii (al massimo {max} file).",
  "portal.nuova.files.add": "Aggiungi un file",
  "portal.nuova.files.none": "Nessun allegato.",
  "portal.nuova.files.remove": "Togli",
  "portal.nuova.files.removeNamed": "Togli l'allegato {name}",
  "portal.nuova.files.uploading": "Carico {name}…",
  "portal.nuova.files.full": "Hai raggiunto il massimo di {max} file.",
  "portal.nuova.optionalEmpty": "facoltativo, non indicato",
  "portal.nuova.after.title": "Dopo l'invio",
  "portal.nuova.after.read":
    "La richiesta arriva a chi la segue: la legge, controlla che sia completa e ti scrive qui se serve altro.",
  "portal.nuova.after.follow":
    "Ne segui lo stato nella pagina della richiesta: a ogni passo ti arriva anche una notifica.",
  "portal.nuova.after.fix":
    "Finché non è presa in carico puoi correggerla; dopo puoi segnalare a chi la segue che cosa va corretto.",

  // Notifiche del portale.
  "portal.notif.movedMany": {
    one: "{count} richiesta è passata in «{to}»",
    other: "{count} richieste sono passate in «{to}»",
  },
  "portal.notif.last": "ultimo:",
  "portal.notif.firma": "<b>Aspetta la tua decisione:</b> {key} «{title}»",
  "portal.home.showAll": "Mostra tutte ({count})",
  "portal.home.showFewer": "Mostra meno",
  "portal.home.showClosed": "Mostra le chiuse ({count})",
  "portal.home.hideClosed": "Nascondi le chiuse",
  "portal.home.noneOpen": "Nessuna richiesta aperta.",

  // «Sollecita».
  "portal.sollecita.button": "Sollecita",
  "portal.sollecita.title": "Sollecita chi la segue",
  "portal.sollecita.what":
    "Mandi un avviso a {who}: ricorda che aspetti una risposta. Si può fare una volta al giorno.",
  "portal.sollecita.message": "Messaggio (facoltativo)",
  "portal.sollecita.confirm": "Manda il sollecito",
  "portal.sollecita.done": "Hai sollecitato {when}: potrai farlo di nuovo domani.",
  "portal.notif.nudge": "<b>{actor}</b> aspetta una risposta su <b>{key}</b>: «{quote}»",
  "portal.notif.nudgeNoNote": "<b>{actor}</b> aspetta una risposta su <b>{key}</b>.",
} satisfies Source;

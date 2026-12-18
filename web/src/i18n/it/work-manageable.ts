// Il lavoro si gestisce dalla scheda: scadenza, etichette, chi segue, elimina / sposta / cambia tipo, aggiungi figli.
import type { Source } from "../types";

export default {
  "work.gestibile.menu.delete": "Elimina…",
  "work.gestibile.menu.move": "Sposta in un altro team…",
  "work.gestibile.menu.type": "Cambia tipo…",
  "work.gestibile.cancel": "Annulla",
  "work.gestibile.due": "Scadenza",
  "work.gestibile.dueClear": "Togli la scadenza",
  "work.gestibile.labels": "Etichette",
  "work.gestibile.labelRemove": "Togli l'etichetta {name}",
  "work.gestibile.labelPlaceholder": "Scegli o scrivi un'etichetta",
  "work.gestibile.labelAdd": "Aggiungi",
  "work.gestibile.whyReporter": "l'ha segnalato",
  "work.gestibile.whyRole": "ha un ruolo",
  "work.gestibile.you": "{name} (tu)",
  "work.gestibile.followerRemove": "Togli {name} da chi segue",
  "work.gestibile.followerRemoveShort": "Togli",
  "work.gestibile.followerAdd": "Aggiungi una persona",
  "work.gestibile.followerPick": "Scegli una persona",
  "work.gestibile.deleteTitle": "Eliminare {key}?",
  "work.gestibile.deleteNotAllowed": "Non hai il permesso di eliminarlo.",
  "work.gestibile.deleteChildren": {
    one: "Non si può eliminare: ha {count} elemento figlio. Eliminalo o spostalo prima.",
    other: "Non si può eliminare: ha {count} elementi figli. Eliminali o spostali prima.",
  },
  "work.gestibile.deleteLogged":
    "Non si può eliminare: ha {hours} ore registrate, e i costi non si perdono. Annullalo invece di eliminarlo.",
  "work.gestibile.deleteBody":
    "«{title}» sparisce dalla board, dal backlog e dagli elenchi. Il registro delle modifiche conserva chi l'ha eliminato e quando.",
  "work.gestibile.deleteSprint": "Esce anche dallo sprint {sprint}.",
  "work.gestibile.deleteLinks": {
    one: "Ha {count} collegamento con altri elementi: l'altro elemento resta com'è.",
    other: "Ha {count} collegamenti con altri elementi: gli altri elementi restano come sono.",
  },
  "work.gestibile.deleteGo": "Elimina",
  "work.gestibile.moveTitle": "Spostare {key} in un altro team?",
  "work.gestibile.moveNone": "Non c'è un altro team in cui puoi scrivere e che lavori con questo tipo.",
  "work.gestibile.moveTo": "Nel team",
  "work.gestibile.moveKey": "La chiave di {key} cambia: la vecchia continua ad aprirlo.",
  "work.gestibile.moveChildren": {
    one: "Si sposta con lui {count} elemento figlio.",
    other: "Si spostano con lui {count} elementi figli.",
  },
  "work.gestibile.moveParent": "Esce da {parent}, che resta nel team di prima.",
  "work.gestibile.moveSprint": "Esce dallo sprint {sprint} e va in fondo al backlog del nuovo team.",
  "work.gestibile.movePhase":
    "La fase «{phase}» resta; se il nuovo processo non ce l'ha, prende la fase della stessa categoria.",
  "work.gestibile.moveGo": "Sposta",
  "work.gestibile.typeTitle": "Cambiare il tipo di {key}?",
  "work.gestibile.typeNone": "Non c'è un altro tipo di lavoro in cui trasformarlo.",
  "work.gestibile.typeNew": "Nuovo tipo",
  "work.gestibile.typeProcess":
    "Segue il processo del nuovo tipo. La fase resta; se il nuovo processo non ce l'ha, prende quella della stessa categoria. La chiave non cambia.",
  "work.gestibile.typeLost": "Il nuovo tipo non ha questi campi: restano nel dato ma non si vedono più. {fields}",
  "work.gestibile.typeGo": "Cambia tipo",
  "work.gestibile.addChildType": "Tipo da aggiungere",
  "work.gestibile.addChild": "Aggiungi {type}",
  "work.gestibile.addChildPlaceholder": "Titolo ({type})",
  "work.gestibile.addChildButton": "Aggiungi {type}",
} satisfies Source;

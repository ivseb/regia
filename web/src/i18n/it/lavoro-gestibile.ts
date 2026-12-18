// Il lavoro si gestisce dalla scheda: scadenza, etichette, chi segue, elimina / sposta / cambia tipo, aggiungi figli.
import type { Source } from "../types";

export default {
  "lavoro.gestibile.menu.delete": "Elimina…",
  "lavoro.gestibile.menu.move": "Sposta in un altro team…",
  "lavoro.gestibile.menu.type": "Cambia tipo…",
  "lavoro.gestibile.cancel": "Annulla",
  "lavoro.gestibile.due": "Scadenza",
  "lavoro.gestibile.dueClear": "Togli la scadenza",
  "lavoro.gestibile.labels": "Etichette",
  "lavoro.gestibile.labelRemove": "Togli l'etichetta {name}",
  "lavoro.gestibile.labelPlaceholder": "Scegli o scrivi un'etichetta",
  "lavoro.gestibile.labelAdd": "Aggiungi",
  "lavoro.gestibile.whyReporter": "l'ha segnalato",
  "lavoro.gestibile.whyRole": "ha un ruolo",
  "lavoro.gestibile.you": "{name} (tu)",
  "lavoro.gestibile.followerRemove": "Togli {name} da chi segue",
  "lavoro.gestibile.followerRemoveShort": "Togli",
  "lavoro.gestibile.followerAdd": "Aggiungi una persona",
  "lavoro.gestibile.followerPick": "Scegli una persona",
  "lavoro.gestibile.deleteTitle": "Eliminare {key}?",
  "lavoro.gestibile.deleteNotAllowed": "Non hai il permesso di eliminarlo.",
  "lavoro.gestibile.deleteChildren": {
    one: "Non si può eliminare: ha {count} elemento figlio. Eliminalo o spostalo prima.",
    other: "Non si può eliminare: ha {count} elementi figli. Eliminali o spostali prima.",
  },
  "lavoro.gestibile.deleteLogged":
    "Non si può eliminare: ha {hours} ore registrate, e i costi non si perdono. Annullalo invece di eliminarlo.",
  "lavoro.gestibile.deleteBody":
    "«{title}» sparisce dalla board, dal backlog e dagli elenchi. Il registro delle modifiche conserva chi l'ha eliminato e quando.",
  "lavoro.gestibile.deleteSprint": "Esce anche dallo sprint {sprint}.",
  "lavoro.gestibile.deleteLinks": {
    one: "Ha {count} collegamento con altri elementi: l'altro elemento resta com'è.",
    other: "Ha {count} collegamenti con altri elementi: gli altri elementi restano come sono.",
  },
  "lavoro.gestibile.deleteGo": "Elimina",
  "lavoro.gestibile.moveTitle": "Spostare {key} in un altro team?",
  "lavoro.gestibile.moveNone": "Non c'è un altro team in cui puoi scrivere e che lavori con questo tipo.",
  "lavoro.gestibile.moveTo": "Nel team",
  "lavoro.gestibile.moveKey": "La chiave di {key} cambia: la vecchia continua ad aprirlo.",
  "lavoro.gestibile.moveChildren": {
    one: "Si sposta con lui {count} elemento figlio.",
    other: "Si spostano con lui {count} elementi figli.",
  },
  "lavoro.gestibile.moveParent": "Esce da {parent}, che resta nel team di prima.",
  "lavoro.gestibile.moveSprint": "Esce dallo sprint {sprint} e va in fondo al backlog del nuovo team.",
  "lavoro.gestibile.movePhase":
    "La fase «{phase}» resta; se il nuovo processo non ce l'ha, prende la fase della stessa categoria.",
  "lavoro.gestibile.moveGo": "Sposta",
  "lavoro.gestibile.typeTitle": "Cambiare il tipo di {key}?",
  "lavoro.gestibile.typeNone": "Non c'è un altro tipo di lavoro in cui trasformarlo.",
  "lavoro.gestibile.typeNew": "Nuovo tipo",
  "lavoro.gestibile.typeProcess":
    "Segue il processo del nuovo tipo. La fase resta; se il nuovo processo non ce l'ha, prende quella della stessa categoria. La chiave non cambia.",
  "lavoro.gestibile.typeLost": "Il nuovo tipo non ha questi campi: restano nel dato ma non si vedono più. {fields}",
  "lavoro.gestibile.typeGo": "Cambia tipo",
  "lavoro.gestibile.addChildType": "Tipo da aggiungere",
  "lavoro.gestibile.addChild": "Aggiungi {type}",
  "lavoro.gestibile.addChildPlaceholder": "Titolo ({type})",
  "lavoro.gestibile.addChildButton": "Aggiungi {type}",
} satisfies Source;

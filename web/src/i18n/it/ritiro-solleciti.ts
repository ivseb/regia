// Ritiro delle richieste di approvazione, solleciti e scadenze, commento del passaggio di fase
// (verifica di usabilità, prima ondata: B1, G8). Notifications.tsx, ElementSections.tsx, Finance.tsx.
import type { Source } from "../types";

export default {
  "lavoro.notifications.phase.comment": "{key} è passata da {from} a <b>{to}</b>{by}: «{comment}»",
  "lavoro.notifications.phase.withdrawn": "{actor} ha ritirato la richiesta di approvazione di {key}: torna da {from} a <b>{to}</b>, motivo «{comment}»",
  "lavoro.notifications.approval.withdrawn": "{actor} ha <b>ritirato</b> la richiesta di approvazione di {key} (fase {stage}): «{reason}». Non serve più la tua decisione",
  "lavoro.notifications.approval.reminder": "{actor} <b>sollecita la tua decisione</b> su {key}, fase {stage}",
  "lavoro.notifications.approval.overdue": "<b>Approvazione scaduta:</b> {key}, fase {stage}, aspettava la tua decisione entro il {due}",
  "lavoro.notifications.approval.escalation": "<b>Approvazione ferma oltre la scadenza:</b> {key}, fase {stage}, attesa da {waiting}. Puoi sollecitare o riassegnare il passo",

  "lavoro.elementsections.decision.cancelled": "ritirata",

  "budget.fui.status.cancelled": "Ritirato",
  "ritiro.budgetWithdrawn": "Ritirato:",

  "ritiro.button": "Ritira la richiesta di approvazione",
  "ritiro.buttonShort": "Ritira",
  "ritiro.hint": "La decisione non serve più: chi doveva decidere riceve un avviso.",
  "ritiro.hintStage": "La decisione non serve più: la richiesta torna alla fase precedente e chi doveva decidere riceve un avviso.",
  "ritiro.hintBudget": "La versione torna in bozza: la puoi correggere e mandare di nuovo in approvazione.",
  "ritiro.hintTransfer": "Il trasferimento risulta ritirato e non conta nei totali.",
  "ritiro.reason": "Perché la ritiri (resta nella storia)",
  "ritiro.confirm": "Ritira",
  "ritiro.cancel": "Annulla",
  "ritiro.requestedBy": "chiesta da {name}",
  "ritiro.history": "ha ritirato la richiesta di approvazione (fase {stage}), motivo «{reason}»",
  "ritiro.historyBack": "ha ritirato la richiesta di approvazione (fase {stage}) e la richiesta è tornata in {to}, motivo «{reason}»",
  "ritiro.stateWithdrawn": "ha ritirato l'approvazione: da {from} torna a {to}, motivo «{comment}»",
  "ritiro.status.cancelled": "Ritirata",

  "sollecito.button": "Sollecita",
  "sollecito.done": "Sollecito mandato a chi deve decidere.",
  "sollecito.last": "ultimo sollecito {when}",
  "sollecito.due": "da decidere entro il {date}",
  "sollecito.overdue": "scaduta il {date}",
  "sollecito.history": "ha sollecitato la decisione (fase {stage})",
  "sollecito.historyOverdue": "la decisione è scaduta (fase {stage}): avvisati chi decide e i responsabili dell'iter",
} satisfies Source;

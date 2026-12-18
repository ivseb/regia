// Ritiro, sollecito e scadenza delle approvazioni nelle notifiche e nella storia (verifica di usabilità, B1 e G8).
import type { Source } from "../../types";

export default {
  "lavoro.notifications.phase.comment": "{key} è passata da {from} a <b>{to}</b>{by}: «{comment}»",
  "lavoro.notifications.phase.withdrawn":
    "{actor} ha ritirato la richiesta di approvazione di {key}: torna da {from} a <b>{to}</b>, motivo «{comment}»",
  "lavoro.notifications.approval.withdrawn":
    "{actor} ha <b>ritirato</b> la richiesta di approvazione di {key} (fase {stage}): «{reason}». Non serve più la tua decisione",
  "lavoro.notifications.approval.reminder": "{actor} <b>sollecita la tua decisione</b> su {key}, fase {stage}",
  "lavoro.notifications.approval.overdue":
    "<b>Approvazione scaduta:</b> {key}, fase {stage}, aspettava la tua decisione entro il {due}",
  "lavoro.notifications.approval.escalation":
    "<b>Approvazione ferma oltre la scadenza:</b> {key}, fase {stage}, attesa da {waiting}. Puoi sollecitare o riassegnare il passo",
  "lavoro.elementsections.decision.cancelled": "ritirata",
} satisfies Source;

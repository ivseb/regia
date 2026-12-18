// Ritiro, sollecito e scadenza delle approvazioni nelle notifiche e nella storia.
import type { Source } from "../../types";

export default {
  "work.notifications.phase.comment": "{key} è passata da {from} a <b>{to}</b>{by}: «{comment}»",
  "work.notifications.phase.withdrawn":
    "{actor} ha ritirato la richiesta di approvazione di {key}: torna da {from} a <b>{to}</b>, motivo «{comment}»",
  "work.notifications.approval.withdrawn":
    "{actor} ha <b>ritirato</b> la richiesta di approvazione di {key} (fase {stage}): «{reason}». Non serve più la tua decisione",
  "work.notifications.approval.reminder": "{actor} <b>sollecita la tua decisione</b> su {key}, fase {stage}",
  "work.notifications.approval.overdue":
    "<b>Approvazione scaduta:</b> {key}, fase {stage}, aspettava la tua decisione entro il {due}",
  "work.notifications.approval.escalation":
    "<b>Approvazione ferma oltre la scadenza:</b> {key}, fase {stage}, attesa da {waiting}. Puoi sollecitare o riassegnare il passo",
  "work.elementsections.decision.cancelled": "ritirata",
} satisfies Source;

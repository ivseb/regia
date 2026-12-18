// Testi dei gruppi di chiavi «summary.closedElement.», «summary.emptyLine.», «summary.emptyState.», «summary.inApproval.», «summary.closedFinal.», «summary.closedFinalCorrect.», «summary.descriptionHelp.», «summary.historyReason.» e altre.
import type { Source } from "../types";

export default {
  "summary.closedElement": "È chiuso: per modificarlo riaprilo.",
  "summary.emptyLine": "Niente da segnalare su: {what}.",
  "summary.emptyState.reviews": "valutazioni aperte",
  "summary.emptyState.requirements": "requisiti",
  "summary.emptyState.risks": "rischi collegati",
  "summary.inApproval": "In approvazione: per modificare, ritira la richiesta di approvazione.",
  "summary.closedFinal": "È chiuso: non si modifica più.",
  "summary.closedFinalCorrect":
    "È chiuso: non si modifica più. Chi amministra il processo può correggere la fase da «Altro».",

  // Aiuto sotto il campo dei commenti.
  "summary.descriptionHelp.help": "Puoi incollare link e fare elenchi con «-».",
  "summary.historyReason.motivo": "{text}: «{reason}»",

  // eliminazione e archiviazione
  "summary.deleteItem.titolo": "Eliminazione",
  "summary.deleteItem.aiuto": "Non ha storia: se è un doppione o è stato creato per errore, puoi eliminarlo.",
  "summary.deleteItem.elimina": "Elimina",
  "summary.deleteItem.conferma":
    "Eliminare l'elemento? Sparisce da elenchi e ricerche; il registro di audit lo ricorda.",
  "summary.deleteItem.confermaLegami": {
    one: "Eliminare l'elemento? Si toglie anche {count} collegamento con altri elementi.",
    other: "Eliminare l'elemento? Si tolgono anche {count} collegamenti con altri elementi.",
  },
  "summary.deleteItem.storia": "Non si elimina perché ha una storia ({what}): chiudilo con il suo processo.",
  "summary.deleteItem.b.children": { one: "{count} elemento figlio", other: "{count} elementi figli" },
  "summary.deleteItem.b.comments": { one: "{count} commento", other: "{count} commenti" },
  "summary.deleteItem.b.attachments": { one: "{count} allegato", other: "{count} allegati" },
  "summary.deleteItem.b.approvals": { one: "{count} approvazione", other: "{count} approvazioni" },
  "summary.deleteItem.b.work_logs": { one: "{count} registrazione di ore", other: "{count} registrazioni di ore" },
  "summary.deleteItem.b.evidence": { one: "{count} evidenza", other: "{count} evidenze" },
  "summary.deleteItem.b.deployments": { one: "{count} rilascio", other: "{count} rilasci" },
} satisfies Source;

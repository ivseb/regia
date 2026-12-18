// Traduzione inglese di it/summary-states.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/summary-states";

export default {
  "summary.closedElement": "It is closed: reopen it to edit it.",
  "summary.emptyLine": "Nothing to report on: {what}.",
  "summary.emptyState.reviews": "open reviews",
  "summary.emptyState.requirements": "requirements",
  "summary.emptyState.risks": "linked risks",
  "summary.inApproval": "In approval: to edit it, withdraw the approval request.",
  "summary.closedFinal": "It is closed: it can no longer be edited.",
  "summary.closedFinalCorrect":
    "It is closed: it can no longer be edited. Whoever manages the process can correct the phase from «More».",

  "summary.descriptionHelp.help": "You can paste links and make lists with “-”.",
  "summary.historyReason.motivo": "{text}: “{reason}”",

  "summary.deleteItem.titolo": "Deletion",
  "summary.deleteItem.aiuto": "It has no history: if it's a duplicate or was created by mistake, you can delete it.",
  "summary.deleteItem.elimina": "Delete",
  "summary.deleteItem.conferma":
    "Delete the element? It disappears from lists and searches; the audit log keeps a record.",
  "summary.deleteItem.confermaLegami": {
    one: "Delete the element? {count} link with other elements is removed too.",
    other: "Delete the element? {count} links with other elements are removed too.",
  },
  "summary.deleteItem.storia": "It can't be deleted because it has a history ({what}): close it through its process.",
  "summary.deleteItem.b.children": { one: "{count} child element", other: "{count} child elements" },
  "summary.deleteItem.b.comments": { one: "{count} comment", other: "{count} comments" },
  "summary.deleteItem.b.attachments": { one: "{count} attachment", other: "{count} attachments" },
  "summary.deleteItem.b.approvals": { one: "{count} approval", other: "{count} approvals" },
  "summary.deleteItem.b.work_logs": { one: "{count} time entry", other: "{count} time entries" },
  "summary.deleteItem.b.evidence": { one: "{count} piece of evidence", other: "{count} pieces of evidence" },
  "summary.deleteItem.b.deployments": { one: "{count} release", other: "{count} releases" },
} satisfies Translation<typeof it>;

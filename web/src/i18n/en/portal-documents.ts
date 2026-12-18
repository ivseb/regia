// Traduzione inglese di it/portal-documents.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/portal-documents";

export default {
  "portal.documenti.path": "Portal · Documents to write",
  "portal.documenti.title": "Document to write",
  "portal.documenti.back": "← Back to the portal",
  "portal.documenti.notFound": "This document does not exist or you are not the one who writes it.",
  "portal.documenti.fase": "phase {phase}",
  "portal.documenti.versione": "version {n}",
  "portal.documenti.chiApprova": "the approver",
  "portal.documenti.stato.daScrivere": "To write",
  "portal.documenti.stato.inRevisione": "In review",
  "portal.documenti.stato.approvato": "Approved",
  "portal.documenti.stato.nuovaVersione": "New version in draft",
  "portal.documenti.stato.completato": "Completed",
  "portal.documenti.home.title": "Documents to write",
  "portal.documenti.home.count": "{open} to write out of {total}",
  "portal.documenti.home.showAll": "Show all ({count})",
  "portal.documenti.home.intro":
    "The project needs these documents and you are the one who writes them. When a document is ready, send it to review.",
  "portal.documenti.home.write": "Write",
  "portal.documenti.home.open": "Open",
  "portal.documenti.home.openNamed": "Open the document {name}",
  "portal.documenti.sit.daScrivere":
    "Write the document and, when it is ready, send it to review. Approved by: {approvers}.",
  "portal.documenti.sit.inRevisione":
    "It is in review. Approved by: {approvers}. It cannot be changed until the decision.",
  "portal.documenti.sit.approvato":
    "Approved: version {n} applies. If you change it, a new version to approve starts, and the approved one stays in force meanwhile.",
  "portal.documenti.sit.respinto": "Sent back by {who} on {date}. Fix it and send it to review again.",
  "portal.documenti.sit.senzaApprovatori": "This document has no approver: when it is ready, mark it complete.",
  "portal.documenti.sit.nuovaVersione":
    "You are writing a new version: approved version {n} stays in force meanwhile. When it is ready, send it for review. Approved by: {approvers}.",
  "portal.documenti.sit.completato": "Completed.",
  "portal.documenti.lock.altro": "{name} is editing the document (until {time}).",
  "portal.documenti.lock.subentra": "Take over",
  "portal.documenti.testo": "Text",
  "portal.documenti.vuoto": "The document is still empty.",
  "portal.documenti.inVigore": "The approved version {n} of {date} stays in force.",
  "portal.documenti.azioni": "What you can do",
  "portal.documenti.scrivi": "Write the document",
  "portal.documenti.modifica": "Edit",
  "portal.documenti.manda": "Send to review",
  "portal.documenti.completa": "Mark complete",
  "portal.documenti.commento": "Message for the approver (optional)",
  "portal.documenti.commentoAiuto": "For example what changed since the previous version.",
  "portal.documenti.primaScrivi": "First write and save the text: then you can send it to review.",
  "portal.documenti.bloccato": "Why it cannot be sent to review yet",
  "portal.documenti.sentDone":
    "Sent to review. Approved by: {approvers}. You will get a notification when they decide.",
  "portal.documenti.completedDone": "Document completed.",
  "portal.documenti.editor.title": "Write the document",
  "portal.documenti.editor.intro":
    'Write in blocks: type "/" to insert a heading, a list, a table or a callout. The text is saved when you press "Save"; meanwhile a draft stays in this browser.',
  "portal.documenti.editor.bozzaRipresa": "I restored the text you had not saved.",
  "portal.documenti.editor.nota": "Version note (optional)",
  "portal.documenti.editor.notaEsempio": "For example: added the cases of customers in arrears",
  "portal.documenti.editor.salva": "Save",
  "portal.documenti.editor.annulla": "Cancel",
} satisfies Translation<typeof it>;

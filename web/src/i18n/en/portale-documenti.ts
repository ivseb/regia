// Portal: documents to write (pages/PortalDocumenti.tsx).
import type { Translation } from "../types";
import type it from "../it/portale-documenti";

export default {
  "portale.documenti.path": "Portal · Documents to write",
  "portale.documenti.title": "Document to write",
  "portale.documenti.back": "← Back to the portal",
  "portale.documenti.notFound": "This document does not exist or you are not the one who writes it.",
  "portale.documenti.fase": "phase {phase}",
  "portale.documenti.versione": "version {n}",
  "portale.documenti.chiApprova": "the approver",
  "portale.documenti.stato.daScrivere": "To write",
  "portale.documenti.stato.inRevisione": "In review",
  "portale.documenti.stato.approvato": "Approved",
  "portale.documenti.stato.nuovaVersione": "New version in draft",
  "portale.documenti.stato.completato": "Completed",
  "portale.documenti.home.title": "Documents to write",
  "portale.documenti.home.count": "{open} to write out of {total}",
  "portale.documenti.home.showAll": "Show all ({count})",
  "portale.documenti.home.intro":
    "The project needs these documents and you are the one who writes them. When a document is ready, send it to review.",
  "portale.documenti.home.write": "Write",
  "portale.documenti.home.open": "Open",
  "portale.documenti.home.openNamed": "Open the document {name}",
  "portale.documenti.sit.daScrivere":
    "Write the document and, when it is ready, send it to review. Approved by: {approvers}.",
  "portale.documenti.sit.inRevisione":
    "It is in review. Approved by: {approvers}. It cannot be changed until the decision.",
  "portale.documenti.sit.approvato":
    "Approved: version {n} applies. If you change it, a new version to approve starts, and the approved one stays in force meanwhile.",
  "portale.documenti.sit.respinto": "Sent back by {who} on {date}. Fix it and send it to review again.",
  "portale.documenti.sit.senzaApprovatori": "This document has no approver: when it is ready, mark it complete.",
  "portale.documenti.sit.nuovaVersione":
    "You are writing a new version: approved version {n} stays in force meanwhile. When it is ready, send it for review. Approved by: {approvers}.",
  "portale.documenti.sit.completato": "Completed.",
  "portale.documenti.lock.altro": "{name} is editing the document (until {time}).",
  "portale.documenti.lock.subentra": "Take over",
  "portale.documenti.testo": "Text",
  "portale.documenti.vuoto": "The document is still empty.",
  "portale.documenti.inVigore": "The approved version {n} of {date} stays in force.",
  "portale.documenti.azioni": "What you can do",
  "portale.documenti.scrivi": "Write the document",
  "portale.documenti.modifica": "Edit",
  "portale.documenti.manda": "Send to review",
  "portale.documenti.completa": "Mark complete",
  "portale.documenti.commento": "Message for the approver (optional)",
  "portale.documenti.commentoAiuto": "For example what changed since the previous version.",
  "portale.documenti.primaScrivi": "First write and save the text: then you can send it to review.",
  "portale.documenti.bloccato": "Why it cannot be sent to review yet",
  "portale.documenti.sentDone":
    "Sent to review. Approved by: {approvers}. You will get a notification when they decide.",
  "portale.documenti.completedDone": "Document completed.",
  "portale.documenti.editor.title": "Write the document",
  "portale.documenti.editor.intro":
    'Write in blocks: type "/" to insert a heading, a list, a table or a callout. The text is saved when you press "Save"; meanwhile a draft stays in this browser.',
  "portale.documenti.editor.bozzaRipresa": "I restored the text you had not saved.",
  "portale.documenti.editor.nota": "Version note (optional)",
  "portale.documenti.editor.notaEsempio": "For example: added the cases of customers in arrears",
  "portale.documenti.editor.salva": "Save",
  "portale.documenti.editor.annulla": "Cancel",
} satisfies Translation<typeof it>;

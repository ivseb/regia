// Traduzione inglese di it/knowledge-documents.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/knowledge-documents";

export default {
  "knowledge.documentsEmpty.versioneLavoro": "Working version v{version}:",

  "knowledge.newDocument.bozza.titolo": "Shared page",
  "knowledge.newDocument.bozza.testo":
    "This page is visible in the space. Enable control to require review and approval.",
  "knowledge.newDocument.bozza.azione": "Make it controlled",
  "knowledge.newDocument.control.servono":
    'Choose at least one reviewer and one approver: without them, "Send for review" stays blocked.',
  "knowledge.newDocument.nuovo": "New document",
  "knowledge.newDocument.spazio": "Space",

  "knowledge.base.archivioTitolo": "Archiving",
  "knowledge.base.archivioAiuto":
    "An archived space leaves the documents list. Its pages stay readable by whoever could see them and links keep working. You can restore it at any time.",
  "knowledge.base.archivia": "Archive space",
  "knowledge.base.archivioConferma": "Archive “{name}”?",
  "knowledge.base.archiviato": "This space is archived: it no longer appears in the documents list.",
  "knowledge.base.ripristina": "Restore space",
  "knowledge.base.archiviati": { one: "{count} archived space", other: "{count} archived spaces" },
  "knowledge.base.apriImpostazioni": "Settings",

  "knowledge.templates.revisione": "Periodic review",
  "knowledge.templates.revisioneAiuto": "Pages created from this template ask for a review after this period.",
  "knowledge.templates.senzaRevisione": "No periodic review",
  "knowledge.templates.ogniMesi": { one: "Review every month", other: "Review every {count} months" },
  "knowledge.templates.archiviato": "Archived",
  "knowledge.templates.archiviatoAiuto":
    "An archived template is no longer used for new pages; pages already created don't change.",
} satisfies Translation<typeof it>;

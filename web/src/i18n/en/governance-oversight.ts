// Traduzione inglese di it/governance-oversight.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/governance-oversight";

export default {
  "governance.deferExplainMinutes":
    "“Defer” moves the item to another meeting. “Reject” stays on the meeting record: the request is not closed from here.",
  "governance.deferExplain":
    "«Defer» postpones the decision to another session: the request stays where it is. «Reject» closes it instead: it will not be done.",

  "governance.complianceSections.nessuno": "No linked controls.",
  "governance.complianceSections.noneWho": "No linked controls: whoever manages compliance links them.",
  "governance.complianceSections.gruppo": "This item groups other items: controls are linked to the items below.",
  "governance.complianceSections.collega": "Link an existing control",
  "governance.complianceSections.choose": "Choose a control",
  "governance.complianceSections.linkOk": "Link",
  "governance.complianceSections.nuovo": "New control for this requirement",
  "governance.complianceSections.newTitle": "Control title",
  "governance.complianceSections.newExample": "E.g. Annual review of the ICT risk management framework",
  "governance.complianceSections.crea": "Create the control",
  "governance.complianceSections.annulla": "Cancel",
  "governance.requirementsSave": "Save",

  "governance.requirements.scopeHelp":
    "Narrowing the scope to one application removes the other applications' cells, but only if they are still to do: cells already implemented, verified or in exception stay, and then the scope can't change. Whoever implements the requirement stays the same: change them from the roles.",
  "governance.requirements.verifiedSigned":
    "A “Verified” outcome is signed and is never reopened: it stays as proof. If it no longer holds, create a new requirement for the same application and verify it again.",
  "governance.requirements.modifica": "Edit",
  "governance.requirements.modulo": "Edit requirement",
  "governance.requirements.nota":
    "Title and text are changed at the top, on the element. The verification criterion can change until the requirement is being implemented.",

  "governance.controlScopes.doesNotApply": "Doesn't apply here",
  "governance.controlScopes.motivazione": "Why doesn't the control apply to {scope}?",
  "governance.controlScopes.conferma": "Exclude this scope",
  "governance.controlScopes.excluded": "Where it doesn't apply",
  "governance.controlScopes.notApplicable": "not applicable",
  "governance.controlScopes.fromRule": "not applicable by rule {rule}",
  "governance.controlScopes.reapply": "Applies again",
  "governance.controlScopes.decidedBy": "Decided by {who} on {date}",
  "governance.controlScopes.pending": "Decision sent: it takes effect when a second owner approves it.",
  "governance.controlScopes.pendingRow": "not applicable, awaiting approval",
  "governance.teamArchive.archive": "Archive team",
  "governance.teamArchive.conferma":
    "Archive “{name}”? It leaves lists, boards and capacity; time entries and assignments stay.",
  "governance.teamArchive.owns": {
    one: "To archive it, first hand over the application it owns to another team.",
    other: "To archive it, first hand over the {count} applications it owns to other teams.",
  },
  "governance.teamArchive.archived_pl": { one: "{count} archived team", other: "{count} archived teams" },
  "governance.teamArchive.ripristina": "Restore",
  "governance.commonModels.path": "Settings / Organization",
  "governance.commonModels.title": "Common document templates",
  "governance.commonModels.intro":
    "Page templates that apply in every space. Each space can add its own from its settings.",
  "governance.requirementsC5.controlChoice": "Choose the pipeline check",
} satisfies Translation<typeof it>;

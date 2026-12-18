// Traduzione inglese di it/fields.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/fields";

export default {
  "fields.editHint": "Edit",
  "fields.archivedSr": " (archived)",
  "fields.remove": "Remove {name}",
  "fields.deletedOption": "deleted option",
  "fields.unavailableItem": "item unavailable",
  "fields.yes": "Yes",
  "fields.no": "No",
  "fields.searchKeyOrTitle": "Search by key or title",
  "fields.keyOrTitle": "Key (DEM-12) or title",
  "fields.searchGroup": "Search in the {group} group",
  "fields.noOptions": "No options configured.",
  "fields.urlPlaceholder": "https://… and Enter",
  "fields.textPlaceholder": "Type and press Enter",
  "fields.durationPlaceholder": "e.g. 2d 3h 30m",
  "fields.amount": "{name}: amount",
  "fields.currency": "{name}: currency",
  "fields.notEditable": "This type can't be edited.",
  "fields.edit": "Edit",
  "fields.editName": "Edit {name}: ",
  "fields.save": "Save",
  "fields.cancel": "Cancel",
  "fields.clear": "Clear",
  "fields.effetti.title": "Changing “{name}” also changes other things",
  "fields.effetti.process": "The process moves from “{from}” to “{to}”.",
  "fields.effetti.phase": "The phase moves from “{from}” to “{to}”.",
  "fields.effetti.reviews": {
    one: "One open assessment closes: {names}.",
    other: "{count} open assessments close: {names}.",
  },
  "fields.effetti.documents": {
    one: "One document is no longer required: {names}.",
    other: "{count} documents are no longer required: {names}.",
  },
  "fields.effetti.phases": {
    one: "One phase leaves the plan: {names}.",
    other: "{count} phases leave the plan: {names}.",
  },
  "fields.effetti.confirm": "Change it anyway",
  "fields.required": "Required",
  "fields.requiredLower": "required",
  "fields.requiredFrom": "required from {from}",
  "fields.archived": "archived",
  "fields.none": "No fields for this type.",
  "fields.showAll": "Show all fields ({count})",
  "fields.showLess": "Show only the main ones",
  "fields.toFill": "to fill in",

  "fields.elsewhere.altrove.risk":
    "The risk has no extra fields: the assessment on the matrix, treatment, plan and owner are in the “{tab}” tab, under “Assess and treat”.",
  "fields.elsewhere.altrove.incident":
    "The incident has no extra fields: impacts, classification, notifications and timeline are in the “{tab}” tab.",
  "fields.elsewhere.altrove.ict_provider":
    "The provider has no extra fields: details, contracts and the applications it serves are in the “{tab}” tab.",
  "fields.elsewhere.altrove.control":
    "The control has no extra fields: covered requirements, effectiveness and evidence are in the “{tab}” tab.",
  "fields.elsewhere.altrove.evidence":
    "The evidence has no extra fields: controls, validity and validation are in the “{tab}” tab.",
  "fields.elsewhere.altrove.bia": "The BIA has no extra fields: the impact grid, RTO and RPO are in the “{tab}” tab.",
  "fields.elsewhere.altrove.resilience_test":
    "The test has no extra fields: scenario, outcome and findings are in the “{tab}” tab.",
  "fields.elsewhere.altrove.open": "Open “{tab}”",
} satisfies Translation<typeof it>;

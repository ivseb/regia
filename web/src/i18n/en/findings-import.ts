// Traduzione inglese di it/findings-import.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "findings.import.open": "Import from Excel",
  "findings.import.title": "Import Checkmarx results",
  "findings.import.files": "Excel sheets",
  "findings.import.filesHint":
    "You can pick several at once: libraries, images, configurations and secrets. Nothing is saved until you have seen what is inside.",
  "findings.import.branch": "branch {branch}",
  "findings.import.scanned": "scanned on {date}",
  "findings.import.version": "version {version}",
  "findings.import.critical": { one: "{count} critical", other: "{count} critical" },
  "findings.import.high": { one: "{count} high", other: "{count} high" },
  "findings.import.goesTo": "Goes to {application}, part {service}",
  "findings.import.newPart": "Regia does not know it yet. Name of the new part",
  "findings.import.cannotCreate": "Regia does not know it yet: whoever configures DevSecOps can link it.",
  "findings.import.application": "Application of the new parts",
  "findings.import.replaces":
    "For each project the new sheet replaces the one imported before: what is no longer there counts as fixed. Projects that are not in the sheet stay as they are.",
  "findings.import.save": { one: "Import {count} project", other: "Import {count} projects" },
  "findings.import.done": {
    one: "{count} problem imported. You find it in this list and in Actions.",
    other: "{count} problems imported. You find them in this list and in Actions.",
  },
  "findings.import.already": "These sheets had already been imported: nothing changed.",
  "findings.import.problem.unknown_sheet": {
    one: "Sheet “{sheet}” has no results I recognise: skipped.",
    other: "Sheet “{sheet}” has no results I recognise: skipped.",
  },
  "findings.import.problem.skipped_rows": {
    one: "In sheet “{sheet}” {count} row does not say project, severity or problem: skipped.",
    other: "In sheet “{sheet}” {count} rows do not say project, severity or problem: skipped.",
  },
} satisfies Source;

// Traduzione inglese di it/traceability.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "traceability.origine": "Source",
  "traceability.progetto": "Project",
  "traceability.richiesta": "Request",
  "traceability.totale": "{n} requirements across visible sources",
  "traceability.ambito": "Filters, changes and exports apply to the selected source.",
  "traceability.unavailable": "Partial counts. Select a source for details.",
  "traceability.metodo.manual": "Manual verification",
  "traceability.metodo.evidence": "Automated evidence",
  "traceability.metodo.pentest": "Penetration test",
  "traceability.metodo.audit": "Audit",
  "traceability.senza": "No linked test case",
  "traceability.parziale": "Partial matrix. Counts and CSV only cover loaded rows.",
  "traceability.cerca": "Filter by key, title or source",
  "traceability.intero": "Download full CSV",
  "traceability.tipi": "{req} requirements · {work} work items",
  "traceability.tab": "Traceability",
  "traceability.title": "Traceability matrix",
  "traceability.intro":
    "Includes linked requests and work from each area. A missing test case alone does not mean verification is missing. Check the verification method for each requirement.",
  "traceability.onlyUncovered": "Only without test cases",
  "traceability.onlyDefects": "Only with open defects",
  "traceability.download": "Download CSV",
  "traceability.totals": "{total} rows, {uncovered} without test cases, {defects} with open defects.",
  "traceability.vuota": "No matching items.",
  "traceability.showAllF": "Show all ({count})",
  "traceability.notCovered": "Not covered by any case",
  "traceability.defects": "Open defects: {list}",
} satisfies Source;

// Project traceability matrix (docs/test-management.md).
import type { Source } from "../types";

export default {
  "tracciabilita.origine": "Source",
  "tracciabilita.progetto": "Project",
  "tracciabilita.richiesta": "Request",
  "tracciabilita.totale": "{n} requirements across visible sources",
  "tracciabilita.ambito": "Filters, changes and exports apply to the selected source.",
  "tracciabilita.nonDisponibile": "Partial counts. Select a source for details.",
  "tracciabilita.metodo.manual": "Manual verification",
  "tracciabilita.metodo.evidence": "Automated evidence",
  "tracciabilita.metodo.pentest": "Penetration test",
  "tracciabilita.metodo.audit": "Audit",
  "tracciabilita.senza": "No linked test case",
  "tracciabilita.parziale": "Partial matrix. Counts and CSV only cover loaded rows.",
  "tracciabilita.cerca": "Filter by key, title or source",
  "tracciabilita.intero": "Download full CSV",
  "tracciabilita.tipi": "{req} requirements · {work} work items",
  "tracciabilita.tab": "Traceability",
  "tracciabilita.title": "Traceability matrix",
  "tracciabilita.intro":
    "Includes linked requests and work from each area. A missing test case alone does not mean verification is missing. Check the verification method for each requirement.",
  "tracciabilita.soloNonCoperti": "Only without test cases",
  "tracciabilita.soloDifetti": "Only with open defects",
  "tracciabilita.scarica": "Download CSV",
  "tracciabilita.totali": "{total} rows, {uncovered} without test cases, {defects} with open defects.",
  "tracciabilita.vuota": "No matching items.",
  "tracciabilita.mostraTutte": "Show all ({count})",
  "tracciabilita.nonCoperto": "Not covered by any case",
  "tracciabilita.difetti": "Open defects: {list}",
} satisfies Source;

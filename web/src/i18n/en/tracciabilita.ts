// Project traceability matrix (docs/test-management.md).
import type { Source } from "../types";

export default {
  "tracciabilita.tab": "Traceability",
  "tracciabilita.title": "Traceability matrix",
  "tracciabilita.intro": "For every epic, story, bug and requirement of the project: which test cases prove it and how they went. Whatever has no cases comes first.",
  "tracciabilita.soloNonCoperti": "Only what is not covered",
  "tracciabilita.soloDifetti": "Only with open defects",
  "tracciabilita.scarica": "Download CSV",
  "tracciabilita.totali": "{total} rows, {uncovered} without test cases, {defects} with open defects.",
  "tracciabilita.vuota": "No rows: there is no epic, story or requirement under the project yet.",
  "tracciabilita.mostraTutte": "Show all ({count})",
  "tracciabilita.nonCoperto": "Not covered by any case",
  "tracciabilita.difetti": "Open defects: {list}",
} satisfies Source;

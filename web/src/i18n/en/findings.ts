// Traduzione inglese di it/findings.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "findings.nuovo": "Add a finding",
  "findings.titolo": "Add a finding by hand",
  "findings.spiega":
    "For what a scanner does not find: the outcome of a penetration test, an audit, a report. It joins the list with the other vulnerabilities, with the application's due date and team.",
  "findings.applicazione": "Application",
  "findings.choose": "Choose…",
  "findings.da_dove": "Where it comes from",
  "findings.tipo.pentest": "Penetration test",
  "findings.tipo.audit": "Audit",
  "findings.tipo.other": "Other report",
  "findings.cosa": "What was found",
  "findings.what_example": "For example: order data readable without authentication",
  "findings.gravita": "Severity",
  "findings.found_on": "Found on",
  "findings.identifier": "Identifier in the report",
  "findings.note_fields":
    "The due date runs from the day it was found: with no date, from today. With no identifier, Regia assigns one.",
  "findings.descrizione": "Description and how to reproduce it",
  "findings.chi": "Who found it",
  "findings.collegamento": "Link to the report",
  "findings.registra": "Record the finding",
  "findings.recorded": "Finding {code} recorded: it is in the list.",
  "findings.entered_manually": "Added by hand · {kind}",
  "findings.found_by": " · found by {who}",
  "findings.recorded_by": "Recorded by {who}.",
  "findings.closes_manually": "No scan closes it on its own: once fixed, mark it as resolved.",
  "findings.evento": "finding added by hand",
} satisfies Source;

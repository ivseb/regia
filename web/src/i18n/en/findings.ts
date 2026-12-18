// Traduzione inglese di it/findings.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "findings.nuovo": "Add a finding",
  "findings.titolo": "Add a finding by hand",
  "findings.spiega":
    "For what a scanner does not find: the outcome of a penetration test, an audit, a report. It joins the list with the other vulnerabilities, with the application's due date and team.",
  "findings.applicazione": "Application",
  "findings.scegli": "Choose…",
  "findings.da_dove": "Where it comes from",
  "findings.tipo.pentest": "Penetration test",
  "findings.tipo.audit": "Audit",
  "findings.tipo.other": "Other report",
  "findings.cosa": "What was found",
  "findings.cosa_esempio": "For example: order data readable without authentication",
  "findings.gravita": "Severity",
  "findings.trovato_il": "Found on",
  "findings.identificativo": "Identifier in the report",
  "findings.nota_campi":
    "The due date runs from the day it was found: with no date, from today. With no identifier, Regia assigns one.",
  "findings.descrizione": "Description and how to reproduce it",
  "findings.chi": "Who found it",
  "findings.collegamento": "Link to the report",
  "findings.registra": "Record the finding",
  "findings.registrato": "Finding {code} recorded: it is in the list.",
  "findings.inserito_a_mano": "Added by hand · {kind}",
  "findings.trovato_da": " · found by {who}",
  "findings.registrato_da": "Recorded by {who}.",
  "findings.si_chiude_a_mano": "No scan closes it on its own: once fixed, mark it as resolved.",
  "findings.evento": "finding added by hand",
} satisfies Source;

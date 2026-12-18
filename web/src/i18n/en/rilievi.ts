// Rilievi inseriti a mano tra le vulnerabilità (pages/vulnerabilities/ManualFinding.tsx).
import type { Source } from "../types";

export default {
  "rilievi.nuovo": "Add a finding",
  "rilievi.titolo": "Add a finding by hand",
  "rilievi.spiega":
    "For what a scanner does not find: the outcome of a penetration test, an audit, a report. It joins the list with the other vulnerabilities, with the application's due date and team.",
  "rilievi.applicazione": "Application",
  "rilievi.scegli": "Choose…",
  "rilievi.da_dove": "Where it comes from",
  "rilievi.tipo.pentest": "Penetration test",
  "rilievi.tipo.audit": "Audit",
  "rilievi.tipo.other": "Other report",
  "rilievi.cosa": "What was found",
  "rilievi.cosa_esempio": "For example: order data readable without authentication",
  "rilievi.gravita": "Severity",
  "rilievi.trovato_il": "Found on",
  "rilievi.identificativo": "Identifier in the report",
  "rilievi.nota_campi":
    "The due date runs from the day it was found: with no date, from today. With no identifier, Regia assigns one.",
  "rilievi.descrizione": "Description and how to reproduce it",
  "rilievi.chi": "Who found it",
  "rilievi.collegamento": "Link to the report",
  "rilievi.registra": "Record the finding",
  "rilievi.registrato": "Finding {code} recorded: it is in the list.",
  "rilievi.inserito_a_mano": "Added by hand · {kind}",
  "rilievi.trovato_da": " · found by {who}",
  "rilievi.registrato_da": "Recorded by {who}.",
  "rilievi.si_chiude_a_mano": "No scan closes it on its own: once fixed, mark it as resolved.",
  "rilievi.evento": "finding added by hand",
} satisfies Source;

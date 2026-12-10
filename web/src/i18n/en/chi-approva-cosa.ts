// “Who approves”: the name of the thing being decided in the “What changes if you publish” sentences (K10) and “New case” (K7).
import type { Translation } from "../types";
import type it from "../it/chi-approva-cosa";

export default {
  "chi.approva.nuovoCaso": "New case",
  "chi.approva.cosa.process": { one: "request", other: "requests" },
  "chi.approva.cosa.process.aperti": { one: "open", other: "open" },
  "chi.approva.cosa.kb_document": { one: "document", other: "documents" },
  "chi.approva.cosa.kb_document.aperti": { one: "open", other: "open" },
  "chi.approva.cosa.budget": { one: "budget request", other: "budget requests" },
  "chi.approva.cosa.budget.aperti": { one: "open", other: "open" },
  "chi.approva.cosa.budget_transfer": { one: "transfer", other: "transfers" },
  "chi.approva.cosa.budget_transfer.aperti": { one: "open", other: "open" },
  "chi.approva.cosa.risk_acceptance": { one: "acceptance", other: "acceptances" },
  "chi.approva.cosa.risk_acceptance.aperti": { one: "open", other: "open" },
  "chi.approva.cosa.exception": { one: "waiver", other: "waivers" },
  "chi.approva.cosa.exception.aperti": { one: "open", other: "open" },
  "chi.approva.cosa.vuln_exception": { one: "exception", other: "exceptions" },
  "chi.approva.cosa.vuln_exception.aperti": { one: "open", other: "open" },
  "chi.approva.cosa.gate_override": { one: "override", other: "overrides" },
  "chi.approva.cosa.gate_override.aperti": { one: "open", other: "open" },
  "chi.approva.cosa.project_gate": { one: "gate", other: "gates" },
  "chi.approva.cosa.project_gate.aperti": { one: "open", other: "open" },
  "chi.approva.cosa.change_request": { one: "change", other: "changes" },
  "chi.approva.cosa.change_request.aperti": { one: "open", other: "open" },
  "chi.approva.cosa.other": { one: "request", other: "requests" },
  "chi.approva.cosa.other.aperti": { one: "open", other: "open" },
} satisfies Translation<typeof it>;

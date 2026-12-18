// Tuning 3-A: usability touches on the Vulnerabilities page (pages/Vulnerabilities.tsx, pages/vulnerabilities/):
// actions in the detail, collapsible dashboard with reminders, triage explanations.
import type { Source } from "../types";

export default {
  // Collapsible dashboard.

  // Vulnerability detail.
  "accordatura3.vulnerabilita.dettaglio.azioni": "Actions on this vulnerability",
  "accordatura3.vulnerabilita.dettaglio.strato_immagine": "image",
  "accordatura3.vulnerabilita.dettaglio.strato_applicazione": "application",

  // Triage.
  "accordatura3.vulnerabilita.triage.manca": "To declare you still need: {cosa}.",
  "accordatura3.vulnerabilita.triage.manca_status": "the answer",
  "accordatura3.vulnerabilita.triage.manca_scope": "the application",
  "accordatura3.vulnerabilita.triage.manca_justification": "the reason",
  "accordatura3.vulnerabilita.triage.manca_note": "«how do you know»",
  "accordatura3.vulnerabilita.triage.manca_until": "a valid date",
  "accordatura3.vulnerabilita.triage.non_puoi":
    "The statement is written by security, or by the team lead for the team's own applications.",

  // Exceptions tab.
  "accordatura3.vulnerabilita.vista.eccezioni_triage": "Exceptions and triage",
} satisfies Source;

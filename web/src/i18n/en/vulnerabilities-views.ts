// Traduzione inglese di it/vulnerabilities-views.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "vulnerabilities.detailView.azioni": "Actions on this vulnerability",
  "vulnerabilities.detailView.image_layer": "image",
  "vulnerabilities.detailView.application_layer": "application",

  "vulnerabilities.triageView.manca": "To declare you still need: {cosa}.",
  "vulnerabilities.triageView.missing_status": "the answer",
  "vulnerabilities.triageView.missing_scope": "the application",
  "vulnerabilities.triageView.missing_justification": "the reason",
  "vulnerabilities.triageView.missing_note": "«how do you know»",
  "vulnerabilities.triageView.missing_until": "a valid date",
  "vulnerabilities.triageView.you_cannot":
    "The statement is written by security, or by the team lead for the team's own applications.",

  "vulnerabilities.viewHint.exceptions_triage": "Exceptions and triage",
} satisfies Source;

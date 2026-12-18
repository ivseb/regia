// Traduzione inglese di it/findings-correction.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "findings.correggi": "Correct",
  "findings.correggi_titolo": "Correct the finding",
  "findings.correggi_spiega":
    "Change what was wrong: title, severity, description, application. If you change the severity or the application, the due date is recalculated. The history records who corrected it.",
  "findings.correggi_solo_test": "The finding comes from a test: it can only move between the test's applications.",
  "findings.correggi_salva": "Save the correction",
  "findings.evento_corretto": "Finding corrected",
} satisfies Source;

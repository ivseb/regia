// Correcting a finding entered by hand (pages/vulnerabilities/ManualFinding.tsx, CorreggiRilievo).
import type { Source } from "../types";

export default {
  "rilievi.correggi": "Correct",
  "rilievi.correggi_titolo": "Correct the finding",
  "rilievi.correggi_spiega":
    "Change what was wrong: title, severity, description, application. If you change the severity or the application, the due date is recalculated. The history records who corrected it.",
  "rilievi.correggi_solo_test": "The finding comes from a test: it can only move between the test's applications.",
  "rilievi.correggi_salva": "Save the correction",
  "rilievi.evento_corretto": "Finding corrected",
} satisfies Source;

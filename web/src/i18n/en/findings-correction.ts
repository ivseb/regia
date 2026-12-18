// Traduzione inglese di it/findings-correction.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "findings.fix": "Correct",
  "findings.fix_title": "Correct the finding",
  "findings.fix_explains":
    "Change what was wrong: title, severity, description, application. If you change the severity or the application, the due date is recalculated. The history records who corrected it.",
  "findings.fix_test_only": "The finding comes from a test: it can only move between the test's applications.",
  "findings.fix_save": "Save the correction",
  "findings.event_corrected": "Finding corrected",
} satisfies Source;

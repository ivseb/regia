// Traduzione inglese di it/settings-requirements-rules.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-requirements-rules";

export default {
  "settings.requirementsQ.regola.requirementGuide":
    "Creates a real requirement: when the assessment is closed (favorable outcome or with directives) it enters the Requirements module, as an application requirement if the assessment is about an impact, as a project one if it is about the request; the assessing team verifies it.",
  "settings.requirementsQ.regola.prescriptionGuide":
    "Proposes a directive to the team, which accepts or discards it; an accepted directive then becomes a requirement.",
  "settings.requirementsQ.regola.titolo": "Requirement title (optional)",
  "settings.requirementsQ.regola.titlePlaceholder": "If empty it is taken from the text",
  "settings.requirementsQ.regola.metodo": "Verification",
  "settings.requirementsQ.regola.manuale": "Manual, with a signature",
  "settings.requirementsQ.regola.evidenza": "Automatic from evidence",
  "settings.requirementsQ.regola.controllo": "Check key",
} satisfies Translation<typeof it>;

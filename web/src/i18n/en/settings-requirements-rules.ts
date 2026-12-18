// Traduzione inglese di it/settings-requirements-rules.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-requirements-rules";

export default {
  "settings.requisitiQ.regola.guidaRequisito":
    "Creates a real requirement: when the assessment is closed (favorable outcome or with directives) it enters the Requirements module, as an application requirement if the assessment is about an impact, as a project one if it is about the request; the assessing team verifies it.",
  "settings.requisitiQ.regola.guidaPrescrizione":
    "Proposes a directive to the team, which accepts or discards it; an accepted directive then becomes a requirement.",
  "settings.requisitiQ.regola.titolo": "Requirement title (optional)",
  "settings.requisitiQ.regola.titoloPlaceholder": "If empty it is taken from the text",
  "settings.requisitiQ.regola.metodo": "Verification",
  "settings.requisitiQ.regola.manuale": "Manual, with a signature",
  "settings.requisitiQ.regola.evidenza": "Automatic from evidence",
  "settings.requisitiQ.regola.controllo": "Check key",
} satisfies Translation<typeof it>;

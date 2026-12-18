// Traduzione inglese di it/casa-ready-actions.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/casa-ready-actions";

export default {
  "casa.whatToDo.q.azDomanda": "Add or remove a question in my team's questionnaire",
  "casa.whatToDo.q.azCampo": "Make a field required from a phase",
  "casa.whatToDo.q.azIndietro": "Add a step to go back",
  "casa.whatToDo.q.azSla": "Change the days to fix vulnerabilities of a severity",
  "casa.whatToDo.q.azNorma": "Say that a requirement applies to an application too",
  "casa.indice.e.azDomanda.t": "Question in a questionnaire",
  "casa.indice.e.azDomanda.d": "Add or remove a question in your team's questionnaire, with a preview.",
  "casa.indice.e.azDomanda.k": "ready action questionnaire question add remove opinion team",
  "casa.indice.e.azCampo.t": "Field required from a phase",
  "casa.indice.e.azCampo.d": "Choose process, phase and field: the field must be filled in to enter the phase.",
  "casa.indice.e.azCampo.k": "ready action required mandatory field fill phase check",
  "casa.indice.e.azIndietro.t": "Step to go back",
  "casa.indice.e.azIndietro.d": "Add a step from a phase to an earlier one and move the waiting requests.",
  "casa.indice.e.azIndietro.k": "ready action go back reopen resume step phase waiting requests",
  "casa.indice.e.azSla.t": "Days to fix",
  "casa.indice.e.azSla.d": "Change the days to fix vulnerabilities of a severity, with how many change due date.",
  "casa.indice.e.azSla.k": "ready action sla due date days severity vulnerabilities security",
  "casa.indice.e.azNorma.t": "Requirement for an application",
  "casa.indice.e.azNorma.d": "Mark a requirement as applicable to an application, with a second owner's approval.",
  "casa.indice.e.azNorma.k": "ready action legal requirement regulation applicability application scope",
} satisfies Translation<typeof it>;

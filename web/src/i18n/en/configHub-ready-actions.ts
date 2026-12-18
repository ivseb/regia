// Traduzione inglese di it/configHub-ready-actions.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/configHub-ready-actions";

export default {
  "configHub.whatToDo.q.azDomanda": "Add or remove a question in my team's questionnaire",
  "configHub.whatToDo.q.azCampo": "Make a field required from a phase",
  "configHub.whatToDo.q.azIndietro": "Add a step to go back",
  "configHub.whatToDo.q.azSla": "Change the days to fix vulnerabilities of a severity",
  "configHub.whatToDo.q.azNorma": "Say that a requirement applies to an application too",
  "configHub.indice.e.azDomanda.t": "Question in a questionnaire",
  "configHub.indice.e.azDomanda.d": "Add or remove a question in your team's questionnaire, with a preview.",
  "configHub.indice.e.azDomanda.k": "ready action questionnaire question add remove opinion team",
  "configHub.indice.e.azCampo.t": "Field required from a phase",
  "configHub.indice.e.azCampo.d": "Choose process, phase and field: the field must be filled in to enter the phase.",
  "configHub.indice.e.azCampo.k": "ready action required mandatory field fill phase check",
  "configHub.indice.e.azIndietro.t": "Step to go back",
  "configHub.indice.e.azIndietro.d": "Add a step from a phase to an earlier one and move the waiting requests.",
  "configHub.indice.e.azIndietro.k": "ready action go back reopen resume step phase waiting requests",
  "configHub.indice.e.azSla.t": "Days to fix",
  "configHub.indice.e.azSla.d": "Change the days to fix vulnerabilities of a severity, with how many change due date.",
  "configHub.indice.e.azSla.k": "ready action sla due date days severity vulnerabilities security",
  "configHub.indice.e.azNorma.t": "Requirement for an application",
  "configHub.indice.e.azNorma.d": "Mark a requirement as applicable to an application, with a second owner's approval.",
  "configHub.indice.e.azNorma.k": "ready action legal requirement regulation applicability application scope",
} satisfies Translation<typeof it>;

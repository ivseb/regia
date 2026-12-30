// Traduzione inglese di it/risks-reporting.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/risks-reporting";

export default {
  "risks.detail.next": "Next step",
  "risks.detail.next.inerente":
    "Assess the inherent likelihood and impact on the matrix: without them the risk cannot move to “Assessed”.",
  "risks.detail.next.trattamento":
    "Choose the treatment: mitigate, transfer or avoid with a plan and a due date (then “Start the treatment”), or accept with the residual risk assessed (then “Request acceptance”).",
  "risks.detail.next.piano": "To start the treatment you need the plan and its due date.",
  "risks.detail.next.residuo":
    "Assess the residual risk: it is needed to request acceptance and to complete the treatment.",

  "risks.detail.notAssessed": "Risk not assessed yet.",
  "risks.detail.openPostmortem": "Postmortem and corrective actions",
  "risks.report.fatto": "You reported risk {key}.",
  "risks.report.chi":
    "{who} takes it over: assesses it on the matrix, chooses the owner and the treatment. You get the updates on the risk page.",
  "risks.report.chiRiskManager":
    "The risk manager takes it over: assesses it on the matrix, chooses the owner and the treatment. You get the updates on the risk page.",
  "risks.report.open": "Open {key}",
  "risks.report.altro": "Report another risk",
  "risks.report.close": "Close",

  "risks.page.report": "Report a risk",
  "risks.page.send": "Report the risk",
  "risks.page.nota": "The risk manager decides the owner, residual risk and treatment.",
} satisfies Translation<typeof it>;

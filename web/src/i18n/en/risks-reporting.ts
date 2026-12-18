// Traduzione inglese di it/risks-reporting.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/risks-reporting";

export default {
  "risks.detail.prossimo": "Next step",
  "risks.detail.prossimo.inerente":
    "Assess the inherent likelihood and impact on the matrix: without them the risk cannot move to “Assessed”.",
  "risks.detail.prossimo.trattamento":
    "Choose the treatment: mitigate, transfer or avoid with a plan and a due date (then “Start the treatment”), or accept with the residual risk assessed (then “Request acceptance”).",
  "risks.detail.prossimo.piano": "To start the treatment you need the plan and its due date.",
  "risks.detail.prossimo.residuo":
    "Assess the residual risk: it is needed to request acceptance and to complete the treatment.",

  "risks.report.fatto": "You reported risk {key}.",
  "risks.report.chi":
    "{who} takes it over: assesses it on the matrix, chooses the owner and the treatment. You get the updates on the risk page.",
  "risks.report.chiRiskManager":
    "The risk manager takes it over: assesses it on the matrix, chooses the owner and the treatment. You get the updates on the risk page.",
  "risks.report.apri": "Open {key}",
  "risks.report.altro": "Report another risk",
  "risks.report.chiudi": "Close",

  "risks.page.segnala": "Report a risk",
  "risks.page.invia": "Report the risk",
  "risks.page.nota": "The risk manager decides the owner, residual risk and treatment.",
} satisfies Translation<typeof it>;

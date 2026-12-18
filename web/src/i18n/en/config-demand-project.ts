// Traduzione inglese di it/config-demand-project.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "config.demandProjectModel.demand_to_project.nome": "From demand to project",
  "config.demandProjectModel.demand_to_project.testo":
    "The request goes from candidate to “In portfolio” after the budget check; the project is born from it, starts from design and begins only within the approved budget.",
  "config.demandProjectModel.demand_to_project.cambia":
    "Publishes new versions of the request and project processes, adds the project PMO and the area PM, the “what is asked” fields, and the template and row of the business requirements document. Technical reviews move to the project and its work packages. Requests and projects already started keep their path.",
  "config.demandProjectModel.demand_to_project.somma":
    "Apply it once, even after the other models: it includes the reviews part of “Lean demand”.",
} satisfies Source;

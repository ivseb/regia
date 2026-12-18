// “From demand to project” start model and the business requirements document in the project overview.
import type { Source } from "../types";

export default {
  "giro.modello.demand_progetto.nome": "From demand to project",
  "giro.modello.demand_progetto.testo":
    "The request goes from candidate to “In portfolio” after the budget check; the project is born from it, starts from design and begins only within the approved budget.",
  "giro.modello.demand_progetto.cambia":
    "Publishes new versions of the request and project processes, adds the project PMO and the area PM, the “what is asked” fields, and the template and row of the business requirements document. Technical reviews move to the project and its work packages. Requests and projects already started keep their path.",
  "giro.modello.demand_progetto.somma":
    "Apply it once, even after the other models: it includes the reviews part of “Lean demand”.",
  "giro.br.titolo": "Business requirements (BR)",
  "giro.br.bozza": "Draft",
  "giro.br.revisione": "In review",
  "giro.br.approvato": "Approved",
  "giro.br.apri": "Open the page",
} satisfies Source;

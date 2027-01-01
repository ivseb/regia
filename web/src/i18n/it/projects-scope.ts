// Il perimetro del progetto che cambia: chi lo chiede, chi firma, chi segue la richiesta.
import type { Source } from "../types";

export default {
  "projects.scope.hidden": "una voce riservata",
  "projects.scope.out": "Esce dal progetto:",
  "projects.scope.in": "Entra nel progetto:",
  "projects.scope.ifDecided": "Con il sì esce dal piano; con il no resta com'è.",
  "projects.scope.asked":
    "{key} chiede di togliere questa voce. Resta nel piano finché chi firma le modifiche non dice sì.",
  "projects.scope.askedShort": "Da togliere, aspetta {key}",
  "projects.scope.notif.asked": "Nel progetto «{project}» si chiede di cambiare ciò che era approvato ({cr})",
  "projects.scope.notif.approved": "Nel progetto «{project}» cambia ciò che era approvato ({cr})",
  "projects.scope.notif.rejected": "Il progetto «{project}» resta com'era, la modifica {cr} è respinta. Chiedeva",
  "projects.scope.notif.removed": "si toglie {items}",
  "projects.scope.notif.added": "si aggiunge {items}",
} satisfies Source;

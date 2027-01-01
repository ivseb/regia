// Il perimetro del progetto che cambia: chi lo chiede, chi firma, chi segue la richiesta.
import type { Source } from "../types";

export default {
  "projects.scope.hidden": "a confidential item",
  "projects.scope.out": "Leaves the project:",
  "projects.scope.in": "Enters the project:",
  "projects.scope.ifDecided": "A yes takes it out of the plan; a no leaves it as it is.",
  "projects.scope.asked":
    "{key} asks to remove this item. It stays in the plan until whoever signs the changes says yes.",
  "projects.scope.askedShort": "To remove, waiting for {key}",
  "projects.scope.notif.asked": "Project “{project}” asks to change what was approved ({cr})",
  "projects.scope.notif.approved": "What was approved for project “{project}” changes ({cr})",
  "projects.scope.notif.rejected": "Project “{project}” stays as it was, change {cr} was rejected. It asked for",
  "projects.scope.notif.removed": "{items} removed",
  "projects.scope.notif.added": "{items} added",
} satisfies Source;

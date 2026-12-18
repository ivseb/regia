// Traduzione inglese di it/projects-manageable.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/projects-manageable";

export default {
  "projects.manageables.risk.link": "Link an existing risk",
  "projects.manageables.risk.new": "New risk",
  "projects.manageables.risk.search": "Search a risk by name or key",
  "projects.manageables.risk.attach": "Link",
  "projects.manageables.risk.remove": "Remove",
  "projects.manageables.risk.removeAsk":
    "Remove the link between {key} and the project? The risk stays in the register.",
  "projects.manageables.risk.removeAskRequest":
    "Remove the link between {key} and request {via}? The risk stays in the register.",
  "projects.manageables.risk.removeYes": "Yes, remove",
  "projects.manageables.risk.per": "It will be linked to {key}.",
  "projects.manageables.assignee": "Owner",
  "projects.manageables.epic.link": "Link an existing epic",
  "projects.manageables.epic.search": "Search an epic by name or key",
  "projects.manageables.epic.attach": "Link",
  "projects.manageables.epic.detach": "Detach",
  "projects.manageables.epic.detachAsk": "Detach {epic} from this work package? The epic stays on the team board.",
  "projects.manageables.epic.detachYes": "Yes, detach",
  "projects.manageables.remove.title": "Delete the item",
  "projects.manageables.remove.label": "Delete from the plan",
  "projects.manageables.remove.ask": "Delete “{title}” from the plan?",
  "projects.manageables.remove.activities": "Its {count} activities are deleted too.",
  "projects.manageables.remove.deps": "Dependencies to and from this item are removed.",
  "projects.manageables.remove.epics":
    "The {count} team epics are not deleted: they stay on their boards, without the work package.",
  "projects.manageables.remove.supplier":
    "If progress claims or deliverables were already delivered it cannot be deleted: cancel it from the header.",
  "projects.manageables.remove.baseline": "It was in the baseline: removing it counts as a scope deviation.",
  "projects.manageables.remove.final": "This cannot be undone from here.",
  "projects.manageables.remove.yes": "Yes, delete",
  "projects.manageables.request.detach": "Remove from the project",
  "projects.manageables.request.detachAsk":
    "Remove {key} from the project? The work packages created from its impacts stay in the project. You can then link the request to another project.",
  "projects.manageables.request.detachYes": "Yes, remove",
  "projects.manageables.deliverable.edit": "Edit",
  "projects.manageables.deliverable.save": "Save",
  "projects.manageables.deliverable.cancel": "Cancel the deliverable",
  "projects.manageables.deliverable.cancelAsk": "Cancel “{title}”? It will no longer be delivered.",
  "projects.manageables.deliverable.cancelYes": "Yes, cancel",
  "projects.manageables.deliverable.cancelNo": "The process of this deliverable has no “Cancel” step.",
} satisfies Translation<typeof it>;

// Traduzione inglese di it/projects-manageable.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/projects-manageable";

export default {
  "projects.gestibili.risk.link": "Link an existing risk",
  "projects.gestibili.risk.new": "New risk",
  "projects.gestibili.risk.search": "Search a risk by name or key",
  "projects.gestibili.risk.attach": "Link",
  "projects.gestibili.risk.remove": "Remove",
  "projects.gestibili.risk.removeAsk": "Remove the link between {key} and the project? The risk stays in the register.",
  "projects.gestibili.risk.removeAskRequest":
    "Remove the link between {key} and request {via}? The risk stays in the register.",
  "projects.gestibili.risk.removeYes": "Yes, remove",
  "projects.gestibili.risk.per": "It will be linked to {key}.",
  "projects.gestibili.assignee": "Owner",
  "projects.gestibili.epic.link": "Link an existing epic",
  "projects.gestibili.epic.search": "Search an epic by name or key",
  "projects.gestibili.epic.attach": "Link",
  "projects.gestibili.epic.detach": "Detach",
  "projects.gestibili.epic.detachAsk": "Detach {epic} from this work package? The epic stays on the team board.",
  "projects.gestibili.epic.detachYes": "Yes, detach",
  "projects.gestibili.remove.title": "Delete the item",
  "projects.gestibili.remove.label": "Delete from the plan",
  "projects.gestibili.remove.ask": "Delete “{title}” from the plan?",
  "projects.gestibili.remove.activities": "Its {count} activities are deleted too.",
  "projects.gestibili.remove.deps": "Dependencies to and from this item are removed.",
  "projects.gestibili.remove.epics":
    "The {count} team epics are not deleted: they stay on their boards, without the work package.",
  "projects.gestibili.remove.supplier":
    "If progress claims or deliverables were already delivered it cannot be deleted: cancel it from the header.",
  "projects.gestibili.remove.baseline": "It was in the baseline: removing it counts as a scope deviation.",
  "projects.gestibili.remove.final": "This cannot be undone from here.",
  "projects.gestibili.remove.yes": "Yes, delete",
  "projects.gestibili.request.detach": "Remove from the project",
  "projects.gestibili.request.detachAsk":
    "Remove {key} from the project? The work packages created from its impacts stay in the project. You can then link the request to another project.",
  "projects.gestibili.request.detachYes": "Yes, remove",
  "projects.gestibili.deliverable.edit": "Edit",
  "projects.gestibili.deliverable.save": "Save",
  "projects.gestibili.deliverable.cancel": "Cancel the deliverable",
  "projects.gestibili.deliverable.cancelAsk": "Cancel “{title}”? It will no longer be delivered.",
  "projects.gestibili.deliverable.cancelYes": "Yes, cancel",
  "projects.gestibili.deliverable.cancelNo": "The process of this deliverable has no “Cancel” step.",
} satisfies Translation<typeof it>;

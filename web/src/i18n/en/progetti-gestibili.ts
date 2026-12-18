// Project pages: what could be seen and can now be managed. Project risks, owner and removal of a plan item,
// existing epics, requests taken off a project, supplier deliverables.
import type { Translation } from "../types";
import type it from "../it/progetti-gestibili";

export default {
  "progetti.gestibili.risk.link": "Link an existing risk",
  "progetti.gestibili.risk.new": "New risk",
  "progetti.gestibili.risk.search": "Search a risk by name or key",
  "progetti.gestibili.risk.attach": "Link",
  "progetti.gestibili.risk.remove": "Remove",
  "progetti.gestibili.risk.removeAsk": "Remove the link between {key} and the project? The risk stays in the register.",
  "progetti.gestibili.risk.removeAskRequest":
    "Remove the link between {key} and request {via}? The risk stays in the register.",
  "progetti.gestibili.risk.removeYes": "Yes, remove",
  "progetti.gestibili.risk.per": "It will be linked to {key}.",
  "progetti.gestibili.assignee": "Owner",
  "progetti.gestibili.epic.link": "Link an existing epic",
  "progetti.gestibili.epic.search": "Search an epic by name or key",
  "progetti.gestibili.epic.attach": "Link",
  "progetti.gestibili.epic.detach": "Detach",
  "progetti.gestibili.epic.detachAsk": "Detach {epic} from this work package? The epic stays on the team board.",
  "progetti.gestibili.epic.detachYes": "Yes, detach",
  "progetti.gestibili.remove.title": "Delete the item",
  "progetti.gestibili.remove.label": "Delete from the plan",
  "progetti.gestibili.remove.ask": "Delete “{title}” from the plan?",
  "progetti.gestibili.remove.activities": "Its {count} activities are deleted too.",
  "progetti.gestibili.remove.deps": "Dependencies to and from this item are removed.",
  "progetti.gestibili.remove.epics":
    "The {count} team epics are not deleted: they stay on their boards, without the work package.",
  "progetti.gestibili.remove.supplier":
    "If progress claims or deliverables were already delivered it cannot be deleted: cancel it from the header.",
  "progetti.gestibili.remove.baseline": "It was in the baseline: removing it counts as a scope deviation.",
  "progetti.gestibili.remove.final": "This cannot be undone from here.",
  "progetti.gestibili.remove.yes": "Yes, delete",
  "progetti.gestibili.request.detach": "Remove from the project",
  "progetti.gestibili.request.detachAsk":
    "Remove {key} from the project? The work packages created from its impacts stay in the project. You can then link the request to another project.",
  "progetti.gestibili.request.detachYes": "Yes, remove",
  "progetti.gestibili.deliverable.edit": "Edit",
  "progetti.gestibili.deliverable.save": "Save",
  "progetti.gestibili.deliverable.cancel": "Cancel the deliverable",
  "progetti.gestibili.deliverable.cancelAsk": "Cancel “{title}”? It will no longer be delivered.",
  "progetti.gestibili.deliverable.cancelYes": "Yes, cancel",
  "progetti.gestibili.deliverable.cancelNo": "The process of this deliverable has no “Cancel” step.",
} satisfies Translation<typeof it>;

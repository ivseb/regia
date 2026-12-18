// Traduzione inglese di it/links.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/links";

export default {
  "links.add": "Add",
  "links.type": "Kind of link",
  "links.target": "Item to link",
  "links.targetPlaceholder": "Search by key or title",
  "links.submit": "Link",
  "links.cancel": "Cancel",
  "links.remove": "remove",
  "links.removeAria": "Remove the link with {key}",
  "links.manage.sprint": "Change it from the sprint",
  "links.manage.test": "Change it from the test case",
  "links.manage.risk": "Change it from the risk or the incident",
  "links.manage.dependencies": "Change it from the dependencies",
  "links.manage.architecture": "Change it from the architecture",
  "links.manage.releases": "Change it from the releases",
  "links.docs.page": "Page to link",
  "links.docs.placeholder": "Search for a page",
  "links.docs.removeAria": "Remove the document {key}",
  "links.parent.epic": "Epic",
  "links.parent.story": "Story",
  "links.parent.any": "Belongs to",
  "links.parent.none": "None",
} satisfies Translation<typeof it>;

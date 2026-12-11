import type { Translation } from "../types";
import type it from "../it/collegamenti";

export default {
  "collegamenti.add": "Add",
  "collegamenti.type": "Kind of link",
  "collegamenti.target": "Item to link",
  "collegamenti.targetPlaceholder": "Search by key or title",
  "collegamenti.submit": "Link",
  "collegamenti.cancel": "Cancel",
  "collegamenti.remove": "remove",
  "collegamenti.removeAria": "Remove the link with {key}",
  "collegamenti.manage.sprint": "Change it from the sprint",
  "collegamenti.manage.test": "Change it from the test case",
  "collegamenti.manage.risk": "Change it from the risk or the incident",
  "collegamenti.manage.dependencies": "Change it from the dependencies",
  "collegamenti.manage.architecture": "Change it from the architecture",
  "collegamenti.manage.releases": "Change it from the releases",
  "collegamenti.docs.page": "Page to link",
  "collegamenti.docs.placeholder": "Search for a page",
  "collegamenti.docs.removeAria": "Remove the document {key}",
  "collegamenti.parent.epic": "Epic",
  "collegamenti.parent.story": "Story",
  "collegamenti.parent.any": "Belongs to",
  "collegamenti.parent.none": "None",
} satisfies Translation<typeof it>;

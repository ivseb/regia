import type { Translation } from "../types";
import type it from "../it/riservatezza";

export default {
  "riservatezza.label": "Restricted access",
  "riservatezza.listMark": "Restricted-access request",
  "riservatezza.headerHint":
    "Only the people on the list can see it. For everyone else it does not exist: not in searches, not in lists, not in notifications.",
  "riservatezza.title": "Restricted access",
  "riservatezza.intro":
    "Only the people and groups you choose here can see a restricted-access request. This also covers what comes out of the request: impacts and work. It does not depend on the data “Classification”.",
  "riservatezza.always":
    "Always able to see it: whoever created it, its stakeholders, the administrator and the auditors.",
  "riservatezza.toggle": "Restrict access to this request",
  "riservatezza.who": "Who can see it",
  "riservatezza.members": "People",
  "riservatezza.groups": "Groups",
  "riservatezza.membersPlaceholder": "Add a person",
  "riservatezza.groupsPlaceholder": "Add a group",
  "riservatezza.none": "Nobody else: only the people who can always see it.",
  "riservatezza.inherited": "It has restricted access because {key} has. The list is changed there.",
  "riservatezza.inheritedOpen": "Open {key}",
  "riservatezza.save": "Save who can see it",
  "riservatezza.saving": "Saving…",
  "riservatezza.saved": "Done: the request has restricted access.",
  "riservatezza.savedList": "Done: the list has changed.",
  "riservatezza.removed": "Done: the request no longer has restricted access.",
  "riservatezza.remove": "Remove restricted access",
  "riservatezza.removeConfirm":
    "Remove restricted access? From now on everyone who can read requests can see this one again.",
  "riservatezza.removeWho":
    "Only the person who restricted access, the person responsible or the administrator can lift the restriction.",
  "riservatezza.keepMe":
    "You stay on the list even if you don't pick yourself: you can't lose sight of your own request.",
  "riservatezza.readOnly": "Only people who can edit the request change the list.",
  "riservatezza.history.on": "restricted access to the request",
  "riservatezza.history.off": "removed the restricted access",
  "riservatezza.history.list": "changed who can see the restricted-access request",
} satisfies Translation<typeof it>;

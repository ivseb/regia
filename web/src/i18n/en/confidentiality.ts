// Traduzione inglese di it/confidentiality.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/confidentiality";

export default {
  "confidentiality.label": "Restricted access",
  "confidentiality.listMark": "Restricted-access request",
  "confidentiality.headerHint":
    "Only the people on the list can see it. For everyone else it does not exist: not in searches, not in lists, not in notifications.",
  "confidentiality.title": "Restricted access",
  "confidentiality.intro":
    "Only the people and groups you choose here can see a restricted-access request. This also covers what comes out of the request: impacts and work. It does not depend on the data “Classification”.",
  "confidentiality.always":
    "Always able to see it: whoever created it, its stakeholders, the administrator and the auditors.",
  "confidentiality.toggle": "Restrict access to this request",
  "confidentiality.who": "Who can see it",
  "confidentiality.members": "People",
  "confidentiality.groups": "Groups",
  "confidentiality.membersPlaceholder": "Add a person",
  "confidentiality.groupsPlaceholder": "Add a group",
  "confidentiality.none": "Nobody else: only the people who can always see it.",
  "confidentiality.inherited": "It has restricted access because {key} has. The list is changed there.",
  "confidentiality.inheritedOpen": "Open {key}",
  "confidentiality.save": "Save who can see it",
  "confidentiality.saving": "Saving…",
  "confidentiality.saved": "Done: the request has restricted access.",
  "confidentiality.savedList": "Done: the list has changed.",
  "confidentiality.removed": "Done: the request no longer has restricted access.",
  "confidentiality.remove": "Remove restricted access",
  "confidentiality.removeConfirm":
    "Remove restricted access? From now on everyone who can read requests can see this one again.",
  "confidentiality.removeWho":
    "Only the person who restricted access, the person responsible or the administrator can lift the restriction.",
  "confidentiality.keepMe":
    "You stay on the list even if you don't pick yourself: you can't lose sight of your own request.",
  "confidentiality.readOnly": "Only people who can edit the request change the list.",
  "confidentiality.history.on": "restricted access to the request",
  "confidentiality.history.off": "removed the restricted access",
  "confidentiality.history.list": "changed who can see the restricted-access request",
} satisfies Translation<typeof it>;

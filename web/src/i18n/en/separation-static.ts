// Traduzione inglese di it/separation-static.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/separation-static";

export default {
  "separation.mode.title": "Incompatible roles",
  "separation.mode.help":
    "For each role you can say which others it should not share a person with. Here you choose what happens when an assignment puts them together.",
  "separation.mode.label": "When an assignment puts two incompatible roles together",
  "separation.mode.warn": "Warn and assign anyway",
  "separation.mode.block": "Block: only administrators can go ahead, with a reason",
  "separation.mode.saved": "Saved.",
  "separation.opener.title": "Who opens a request and who approves it",
  "separation.opener.help":
    "By default the person who opens a request can't be its sponsor, nor approve it or its budget: it takes someone else. If the same person asks and decides, for example in a very small group, you can allow it.",
  "separation.opener.allow": "The person who opens a request can be its sponsor and approve its budget",
  "separation.role.title": "Incompatible with",
  "separation.role.help": "The same person should not have this role and one of the chosen ones over the same scopes.",
  "separation.role.none": "There are no other roles.",
  "separation.role.save": "Save",
  "separation.role.saved": "Saved.",
  "separation.warn.title": "Incompatible roles",
  "separation.warn.item": "{member} already has “{other}”: with “{role}” the two roles are incompatible.",
  "separation.warn.proceed": "The assignment goes ahead anyway and the warning stays in the log.",
  "separation.blocked.cannot":
    "The organization does not allow this combination. Pick someone else or ask an administrator.",
  "separation.blocked.override": "Reason for the exception",
  "separation.blocked.assignAnyway": "Assign as administrator",
  "separation.blocked.overrideHelp": "Administrators can still assign it, as an override: the reason stays in the log.",
  "separation.recompute.open": "Recalculate signers…",
  "separation.recompute.title": "Recalculate who signs",
  "separation.recompute.intro":
    "Who signs “{approver}” was decided when the step opened. After a reorganization you can recalculate it: the role is looked up again on the object, on the responsible unit and above it, then on the organization.",
  "separation.recompute.reason": "Why you are recalculating",
  "separation.recompute.reasonHelp": "It stays in the log, with who signed before and who signs now.",
  "separation.recompute.confirm": "Recalculate",
  "separation.recompute.cancel": "Cancel",
  "separation.quorum.bodyUnreachable":
    "The quorum cannot be reached: {voting} active voting members, {required} needed. Change the members or the quorum.",
  "separation.quorum.meetingUnreachable":
    "The quorum cannot be reached: {voting} active voting members, {required} needed. The meeting will not be able to decide.",
} satisfies Translation<typeof it>;

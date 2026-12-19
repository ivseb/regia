// Traduzione inglese di it/assignments.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/assignments";

export default {
  "assignments.title": "Assignments",
  "assignments.help":
    "Whoever holds a role on this unit also holds it on its sub-units, unless it says “this unit only”: they see and work on the items of this part of the organization.",
  "assignments.none": "No assignments on this unit.",
  "assignments.assign": "Assign a role",
  "assignments.role": "Role",
  "assignments.holderKind": "To whom",
  "assignments.holder.member": "A person",
  "assignments.holder.group": "A group",
  "assignments.holder.unit": "Everyone in a unit",
  "assignments.holderIncludeSub": "Also those in its sub-units",
  "assignments.onlyThisUnit": "This unit only, not its sub-units",
  "assignments.from": "From",
  "assignments.until": "Until (inclusive)",
  "assignments.reason": "Reason",
  "assignments.reasonHint": "It stays in the audit log and on the assignment.",
  "assignments.save": "Assign",
  "assignments.revoke": "Revoke",
  "assignments.revokeTitle": "Revoke the assignment",
  "assignments.revokeHint": "The assignment stops applying now and stays in the history.",
  "assignments.revokeConfirm": "Revoke now",
  "assignments.onlyHere": "this unit only",
  "assignments.since": "from {date}",
  "assignments.untilDate": "until {date}",
  "assignments.ended": "ended",
  "assignments.origin.manual": "given by an administrator",
  "assignments.origin.manager": "given by the unit manager",
  "assignments.origin.idp": "from the corporate identity",
  "assignments.origin.system": "from the structure",
  "assignments.visibility.label": "People without assignments see",
  "assignments.visibility.restricted": "Nothing",
  "assignments.visibility.summary": "The published summary",
  "assignments.visibility.open": "Everything, read-only",
  "assignments.visibility.restrictedHint":
    "Only people with an assignment on this unit or a unit above it, and people involved, see its work.",
  "assignments.visibility.summaryHint":
    "Other internal people see the published summary of the unit's projects, not its stories or confidential requests.",
  "assignments.visibility.openHint": "All internal people read the unit's work; changing it takes an assignment.",
  "assignments.memberRole": "Role of its members",
  "assignments.memberRoleNone": "None",
  "assignments.delegableOnly": "You can assign delegable roles, on this unit and the ones below it, never to yourself.",
} satisfies Translation<typeof it>;

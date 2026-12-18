import type { Translation } from "../types";
import type it from "../it/progetti-fasi";

export default {
  "progetti.governance.review": "Independent review",
  "progetti.governance.reviewRule":
    "One signature is enough. The requester, contributors and previous signers are excluded. Later steps also exclude the group confirming the work in the first step.",
  "progetti.governance.reviewAdded": "{rule} · Step {n} requires an independent review.",
  "progetti.governance.reviewRemoved": "{rule} · Independent review removed from step {n}.",
  "progetti.governance.omitted": "Excluded for involvement in the work · {n}",
  "progetti.governance.oneLeft": "Only one person available",

  "progetti.governance.phase": "Plan phase",
  "progetti.governance.authorized": "Production change already authorized",
  "progetti.governance.approvedChange":
    "The production change has been authorized. This phase still needs its own review.",
  "progetti.governance.policyHint":
    "The first matching rule sets the approval path. Put specific cases first. A renamed phase keeps its original name for routing.",
  "progetti.governance.addPhase": "Add a phase rule",
  "progetti.governance.newPhase": "Choose a phase",
  "progetti.governance.up": "Move rule {n} up",
  "progetti.governance.down": "Move rule {n} down",
  "progetti.governance.original": "Rule for original phase “{name}”",
  "progetti.governance.details": "Show signers for {name}",
  "progetti.governance.evidence":
    "For Deployment, authorization requires a single linked request, one authorized change without open conditions and one valid planned production release.",
  "progetti.governance.groupOne": "One group member signs",
  "progetti.governance.stage": "Step {n} of {total}",

  "progetti.governance.or": "or",

  "progetti.governance.eligible": "Eligible to sign",
  "progetti.governance.uncovered":
    "No personal signatures available. Check the board meeting or contact the workflow owner.",

  "progetti.governance.changeManager": "Change manager",

  "progetti.mandati.title": "Coverage and responsibilities",
  "progetti.mandati.description":
    "Organization administrators retain all powers. Reviews happen afterwards and apply to this organization only.",
  "progetti.mandati.teams": "Groups without active members",
  "progetti.mandati.bodies": "Boards without spare voters",
  "progetti.mandati.signers": "Named signers without substitutes",
  "progetti.mandati.reviews": "Actions awaiting review",
  "progetti.mandati.open": "Show checks",
  "progetti.mandati.close": "Hide checks",
  "progetti.mandati.rules": "Organization rules",
  "progetti.mandati.guidance":
    "Resolve staffing gaps before enabling restrictions. Rules apply to new actions. Check assignments in People and access.",
  "progetti.mandati.mandates":
    "Require explicit grants for global planning, DevSecOps settings and requirements administration",
  "progetti.mandati.coverage":
    "Check independent signers and quorum on submission. Check fixed recipients when publishing the workflow",
  "progetti.mandati.independent_reviews": "Separate the assessment preparer and decision maker",
  "progetti.mandati.controlled_docs": "Require distinct authors, reviewers and signatories for controlled documents",
  "progetti.mandati.independent_bia": "Separate preparation and approval for each BIA version",
  "progetti.mandati.benefits": "Submit new benefit measurements for sponsor sign-off in Approvals",
  "progetti.mandati.config_reason": "Require a reason when directly publishing sensitive settings as administrator",
  "progetti.mandati.save": "Save rules",
  "progetti.mandati.review": "Record review",
  "progetti.mandati.note": "Reason or review conclusion",
  "progetti.mandati.mine": "A different administrator must review this action.",
  "progetti.mandati.done": "Action recorded",
  "progetti.mandati.teamHelp":
    "Check linked assignments. Ask the area owner to nominate a holder or an eligible substitute.",
  "progetti.mandati.bodyHelp":
    "Active voters include group members. The margin simulates one absence. Attendance is checked at the meeting.",
  "progetti.mandati.namedHelp":
    "Current substitutes, excluding other nominees in the same workflow. Manage delegations in the person’s profile.",
  "progetti.mandati.none": "Nothing to check",
  "progetti.mandati.other": "At least one voter shared with",
  "progetti.mandati.active": "Active members",
  "progetti.mandati.voters": "Voters",
  "progetti.mandati.uses": "Linked assignments",
  "progetti.mandati.oversight": "Configuration responsibilities with fewer than two active holders",
  "progetti.mandati.tom": "Program, stream and project",
  "progetti.mandati.install": "Prepare TOM roles",
  "progetti.mandati.prepared": "TOM roles available",
  "progetti.mandati.matrix":
    "The catalog distinguishes demand and controls compliance, the risk representative and the decision-making board. Setup preserves custom names. People are assigned separately.",
  "progetti.mandati.program": "Program · OPS HUB coordinates. The OPS representative follows the program.",
  "progetti.mandati.stream":
    "Stream · the OPS manager coordinates the stream. The project manager manages the project plan.",
  "progetti.mandati.service":
    "Application · the IT contact handles technical aspects. The data owner measures benefits. The operations owner accepts the handover.",
  "progetti.mandati.implicit": "This role also grants",
  "progetti.mandati.separate": "Assign separately",
  "progetti.mandati.plan": "Planning for all projects",
  "progetti.mandati.dev": "DevSecOps settings",
  "progetti.mandati.req": "Requirements administration",
  "progetti.mandati.biaCombined": "The role can write and sign BIAs. Check the independence rule.",

  "progetti.governance.threshold":
    "Applied immediately up to and including {amount} {cur}. No approval steps for this amount.",
  "progetti.governance.noSign": "No signatures required by the applicable rule.",
  "progetti.governance.conflict":
    "You helped prepare this assessment. A different eligible reviewer must decide. Contact the team lead if no substitute is available.",
  "progetti.governance.bia": "You prepared this version. Approval requires an independent signature.",
  "progetti.governance.docs":
    "A reviewer is also a signatory. Assign different people for this version and keep the author separate.",
  "progetti.governance.author":
    "Choose someone who knows the source. A different person must decide on the recorded result.",
  "progetti.governance.approval": "Open approvals to review the benefit",
  "progetti.governance.measured": "You recorded this result. A different person must decide.",
  "progetti.governance.window": "Release window duties",
  "progetti.governance.count": "{n} of 4 covered",
  "progetti.governance.backup": "Substitute",
  "progetti.governance.reserve": "With active substitute",
  "progetti.governance.noBackup": "No active substitute",
  "progetti.governance.unset": "Unassigned",
  "progetti.governance.owner": "Release owner",
  "progetti.governance.executor": "Operator",
  "progetti.governance.acceptance": "Operational acceptance",
  "progetti.governance.authorizer": "Authorization",
  "progetti.governance.source": "From change",
  "progetti.governance.oper": "Operations",
  "progetti.governance.record": "Save assignment",
  "progetti.governance.advice":
    "These assignments organize the release window. Signatures require the applicable workflow or a valid delegation.",
  "progetti.governance.distinct": "Review overlapping responsibilities before the window.",
  "progetti.governance.manifest":
    "The manifest excludes this item. Request a corrected manifest or an administrative review with grounds.",

  "progetti.governance.locked": "Protected phase",
  "progetti.governance.help":
    "This plan has a baseline. Manage work and request decisions. Submit a change request to alter its structure.",
  "progetti.governance.noMandate": "An explicit planning mandate is needed to change the structure.",
  "progetti.governance.missing": "No matching workflow. Contact the approval administrator.",
  "progetti.governance.blocked":
    "Not enough independent actors or votes. Ask the workflow owner or organization administrator to check substitutes.",
  "progetti.governance.body": "Board",
  "progetti.governance.role": "Assignment",
  "progetti.governance.member": "Individual",
  "progetti.governance.group": "Group",
  "progetti.governance.quorum": "Quorum {n}",
  "progetti.governance.sub": "Substitutes",
  "progetti.governance.excluded": "Requester excluded",
  "progetti.governance.exception": "Request an exception",
  "progetti.governance.explain":
    "Reason and impact. Applies only to this transition. The gate and document requirements stay in force until a decision.",
  "progetti.governance.submit": "Submit to the same approval workflow",
  "progetti.governance.waiver": "Exception",
  "progetti.governance.either": "One signature",
  "progetti.governance.all": "All holders",

  "progetti.fasi.title": "Phases and gates",
  "progetti.fasi.help": "Phases group the plan. A gate asks for an approval before moving on to the next phase.",
  "progetti.fasi.none": "The project has no phases: add one to group the plan.",
  "progetti.fasi.add": "+ Phase",
  "progetti.fasi.addTitle": "New phase",
  "progetti.fasi.name": "Phase name",
  "progetti.fasi.addGo": "Add the phase",
  "progetti.fasi.gateToggle": "An approval is needed to move on to the next phase",
  "progetti.fasi.menu": "Edit",
  "progetti.fasi.menuAria": "Edit the phase {name}",
  "progetti.fasi.menuTitle": "Phase “{name}”",
  "progetti.fasi.rename": "Save the name",
  "progetti.fasi.moveUp": "Move earlier",
  "progetti.fasi.moveDown": "Move later",
  "progetti.fasi.delete": "Delete the phase",
  "progetti.fasi.deleteConfirm": "Yes, delete",
  "progetti.fasi.deleteHint": "The phase's items stay in the plan, without a phase.",
  "progetti.fasi.deleteHintPending":
    "The phase's items stay in the plan, without a phase. The gate approval in progress is cancelled.",
  "progetti.fasi.offPending":
    "Turning the gate off cancels the approval in progress: the approvers no longer find it among their approvals.",
  "progetti.fasi.close": "Close",
  "progetti.fasi.position": "{n} of {total}",
  "progetti.fasi.gate.none": "Moving on to the next phase needs no approval.",
  "progetti.fasi.gate.open": "Moving on to the next phase needs an approval, not requested yet.",
  "progetti.fasi.gate.pending": "Awaiting approval.",
  "progetti.fasi.gate.pendingBy": "Awaiting approval: {names} decides.",
  "progetti.fasi.gate.approved": "Approved.",
  "progetti.fasi.gate.approvedBy": "Approved by {name} on {date}.",
  "progetti.fasi.gate.rejected": "Rejected.",
  "progetti.fasi.gate.rejectedBy": "Rejected by {name} on {date}.",
  "progetti.fasi.gate.comment": "Reason: “{text}”",
  "progetti.fasi.gate.sponsor": "Usually the project sponsor decides: {names}.",
  "progetti.fasi.gate.noSponsor":
    "Usually the project sponsor decides, and none is set yet: add one among the project's people.",
  "progetti.fasi.gate.missingDocs": {
    one: "Before asking for approval this document must be completed:",
    other: "Before asking for approval these {count} documents must be completed:",
  },
  "progetti.fasi.gate.ask": "Request the gate approval",
  "progetti.fasi.gate.askAgain": "Request the approval again",
  "progetti.fasi.gate.label": "Gate",
  "progetti.fasi.editHint":
    "Here you change the plan: name, position, gate. To move forward, request the gate approval from the phase.",
  "progetti.fasi.current": "current",
  "progetti.fasi.gate.after": "Requested after “{name}” is approved.",
  "progetti.fasi.gate.since": { one: "Waiting for {count} day", other: "Waiting for {count} days" },
  "progetti.fasi.gate.sinceToday": "Waiting since today",
  "progetti.fasi.gate.meeting": "{body}: meeting on {date}",
  "progetti.fasi.gate.noMeeting": "{body}: no meeting booked",
  "progetti.fasi.gate.openMeeting": "{body} decides: next meeting on {date}.",
  "progetti.fasi.gate.openNoMeeting": "{body} decides: no meeting planned, one must be booked.",
  "progetti.fasi.gate.members": "Members: {names}.",
  "progetti.fasi.offModel.title": "Turn off the gate required by the template",
  "progetti.fasi.offModel.help":
    "The plan template requires this gate. You can turn it off, but you must say why: the reason stays in the log.",
  "progetti.fasi.offModel.helpPending":
    "The plan template requires this gate. You can turn it off, but you must say why, and the approval in progress is cancelled: the reason stays in the log.",
  "progetti.fasi.offModel.why": "Why are you turning it off",
  "progetti.fasi.offModel.go": "Turn off the gate",
} satisfies Translation<typeof it>;

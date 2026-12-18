// Traduzione inglese di it/projects-stages.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/projects-stages";

export default {
  "projects.governance.review": "Independent review",
  "projects.governance.reviewRule":
    "One signature is enough. The requester, contributors and previous signers are excluded. Later steps also exclude the group confirming the work in the first step.",
  "projects.governance.reviewAdded": "{rule} · Step {n} requires an independent review.",
  "projects.governance.reviewRemoved": "{rule} · Independent review removed from step {n}.",
  "projects.governance.omitted": "Excluded for involvement in the work · {n}",
  "projects.governance.oneLeft": "Only one person available",

  "projects.governance.phase": "Plan phase",
  "projects.governance.authorized": "Production change already authorized",
  "projects.governance.approvedChange":
    "The production change has been authorized. This phase still needs its own review.",
  "projects.governance.policyHint":
    "The first matching rule sets the approval path. Put specific cases first. A renamed phase keeps its original name for routing.",
  "projects.governance.addPhase": "Add a phase rule",
  "projects.governance.newPhase": "Choose a phase",
  "projects.governance.up": "Move rule {n} up",
  "projects.governance.down": "Move rule {n} down",
  "projects.governance.original": "Rule for original phase “{name}”",
  "projects.governance.details": "Show signers for {name}",
  "projects.governance.evidence":
    "For Deployment, authorization requires a single linked request, one authorized change without open conditions and one valid planned production release.",
  "projects.governance.groupOne": "One group member signs",
  "projects.governance.stage": "Step {n} of {total}",

  "projects.governance.or": "or",

  "projects.governance.eligible": "Eligible to sign",
  "projects.governance.uncovered":
    "No personal signatures available. Check the board meeting or contact the workflow owner.",

  "projects.governance.changeManager": "Change manager",

  "projects.mandati.title": "Coverage and responsibilities",
  "projects.mandati.description":
    "Organization administrators retain all powers. Reviews happen afterwards and apply to this organization only.",
  "projects.mandati.teams": "Groups without active members",
  "projects.mandati.bodies": "Boards without spare voters",
  "projects.mandati.signers": "Named signers without substitutes",
  "projects.mandati.reviews": "Actions awaiting review",
  "projects.mandati.open": "Show checks",
  "projects.mandati.close": "Hide checks",
  "projects.mandati.rules": "Organization rules",
  "projects.mandati.guidance":
    "Resolve staffing gaps before enabling restrictions. Rules apply to new actions. Check assignments in People and access.",
  "projects.mandati.mandates":
    "Require explicit grants for global planning, DevSecOps settings and requirements administration",
  "projects.mandati.coverage":
    "Check independent signers and quorum on submission. Check fixed recipients when publishing the workflow",
  "projects.mandati.independent_reviews": "Separate the assessment preparer and decision maker",
  "projects.mandati.controlled_docs": "Require distinct authors, reviewers and signatories for controlled documents",
  "projects.mandati.independent_bia": "Separate preparation and approval for each BIA version",
  "projects.mandati.benefits": "Submit new benefit measurements for sponsor sign-off in Approvals",
  "projects.mandati.config_reason": "Require a reason when directly publishing sensitive settings as administrator",
  "projects.mandati.save": "Save rules",
  "projects.mandati.review": "Record review",
  "projects.mandati.note": "Reason or review conclusion",
  "projects.mandati.mine": "A different administrator must review this action.",
  "projects.mandati.done": "Action recorded",
  "projects.mandati.teamHelp":
    "Check linked assignments. Ask the area owner to nominate a holder or an eligible substitute.",
  "projects.mandati.bodyHelp":
    "Active voters include group members. The margin simulates one absence. Attendance is checked at the meeting.",
  "projects.mandati.namedHelp":
    "Current substitutes, excluding other nominees in the same workflow. Manage delegations in the person’s profile.",
  "projects.mandati.none": "Nothing to check",
  "projects.mandati.other": "At least one voter shared with",
  "projects.mandati.active": "Active members",
  "projects.mandati.voters": "Voters",
  "projects.mandati.uses": "Linked assignments",
  "projects.mandati.oversight": "Configuration responsibilities with fewer than two active holders",
  "projects.mandati.tom": "Program, stream and project",
  "projects.mandati.install": "Prepare TOM roles",
  "projects.mandati.prepared": "TOM roles available",
  "projects.mandati.matrix":
    "The catalog distinguishes demand and controls compliance, the risk representative and the decision-making board. Setup preserves custom names. People are assigned separately.",
  "projects.mandati.program": "Program · OPS HUB coordinates. The OPS representative follows the program.",
  "projects.mandati.stream":
    "Stream · the OPS manager coordinates the stream. The project manager manages the project plan.",
  "projects.mandati.service":
    "Application · the IT contact handles technical aspects. The data owner measures benefits. The operations owner accepts the handover.",
  "projects.mandati.implicit": "This role also grants",
  "projects.mandati.separate": "Assign separately",
  "projects.mandati.plan": "Planning for all projects",
  "projects.mandati.dev": "DevSecOps settings",
  "projects.mandati.req": "Requirements administration",
  "projects.mandati.biaCombined": "The role can write and sign BIAs. Check the independence rule.",

  "projects.governance.threshold":
    "Applied immediately up to and including {amount} {cur}. No approval steps for this amount.",
  "projects.governance.noSign": "No signatures required by the applicable rule.",
  "projects.governance.conflict":
    "You helped prepare this assessment. A different eligible reviewer must decide. Contact the team lead if no substitute is available.",
  "projects.governance.bia": "You prepared this version. Approval requires an independent signature.",
  "projects.governance.docs":
    "A reviewer is also a signatory. Assign different people for this version and keep the author separate.",
  "projects.governance.author":
    "Choose someone who knows the source. A different person must decide on the recorded result.",
  "projects.governance.approval": "Open approvals to review the benefit",
  "projects.governance.measured": "You recorded this result. A different person must decide.",
  "projects.governance.window": "Release window duties",
  "projects.governance.count": "{n} of 4 covered",
  "projects.governance.backup": "Substitute",
  "projects.governance.reserve": "With active substitute",
  "projects.governance.noBackup": "No active substitute",
  "projects.governance.unset": "Unassigned",
  "projects.governance.owner": "Release owner",
  "projects.governance.executor": "Operator",
  "projects.governance.acceptance": "Operational acceptance",
  "projects.governance.authorizer": "Authorization",
  "projects.governance.source": "From change",
  "projects.governance.oper": "Operations",
  "projects.governance.record": "Save assignment",
  "projects.governance.advice":
    "These assignments organize the release window. Signatures require the applicable workflow or a valid delegation.",
  "projects.governance.distinct": "Review overlapping responsibilities before the window.",
  "projects.governance.manifest":
    "The manifest excludes this item. Request a corrected manifest or an administrative review with grounds.",

  "projects.governance.locked": "Protected phase",
  "projects.governance.help":
    "This plan has a baseline. Manage work and request decisions. Submit a change request to alter its structure.",
  "projects.governance.noMandate": "An explicit planning mandate is needed to change the structure.",
  "projects.governance.missing": "No matching workflow. Contact the approval administrator.",
  "projects.governance.blocked":
    "Not enough independent actors or votes. Ask the workflow owner or organization administrator to check substitutes.",
  "projects.governance.body": "Board",
  "projects.governance.role": "Assignment",
  "projects.governance.member": "Individual",
  "projects.governance.group": "Group",
  "projects.governance.quorum": "Quorum {n}",
  "projects.governance.sub": "Substitutes",
  "projects.governance.excluded": "Requester excluded",
  "projects.governance.exception": "Request an exception",
  "projects.governance.explain":
    "Reason and impact. Applies only to this transition. The gate and document requirements stay in force until a decision.",
  "projects.governance.submit": "Submit to the same approval workflow",
  "projects.governance.waiver": "Exception",
  "projects.governance.either": "One signature",
  "projects.governance.all": "All holders",

  "projects.fasi.title": "Phases and gates",
  "projects.fasi.help": "Phases group the plan. A gate asks for an approval before moving on to the next phase.",
  "projects.fasi.none": "The project has no phases: add one to group the plan.",
  "projects.fasi.add": "+ Phase",
  "projects.fasi.addTitle": "New phase",
  "projects.fasi.name": "Phase name",
  "projects.fasi.addGo": "Add the phase",
  "projects.fasi.gateToggle": "An approval is needed to move on to the next phase",
  "projects.fasi.menu": "Edit",
  "projects.fasi.menuAria": "Edit the phase {name}",
  "projects.fasi.menuTitle": "Phase “{name}”",
  "projects.fasi.rename": "Save the name",
  "projects.fasi.moveUp": "Move earlier",
  "projects.fasi.moveDown": "Move later",
  "projects.fasi.delete": "Delete the phase",
  "projects.fasi.deleteConfirm": "Yes, delete",
  "projects.fasi.deleteHint": "The phase's items stay in the plan, without a phase.",
  "projects.fasi.deleteHintPending":
    "The phase's items stay in the plan, without a phase. The gate approval in progress is cancelled.",
  "projects.fasi.offPending":
    "Turning the gate off cancels the approval in progress: the approvers no longer find it among their approvals.",
  "projects.fasi.close": "Close",
  "projects.fasi.position": "{n} of {total}",
  "projects.fasi.gate.none": "Moving on to the next phase needs no approval.",
  "projects.fasi.gate.open": "Moving on to the next phase needs an approval, not requested yet.",
  "projects.fasi.gate.pending": "Awaiting approval.",
  "projects.fasi.gate.pendingBy": "Awaiting approval: {names} decides.",
  "projects.fasi.gate.approved": "Approved.",
  "projects.fasi.gate.approvedBy": "Approved by {name} on {date}.",
  "projects.fasi.gate.rejected": "Rejected.",
  "projects.fasi.gate.rejectedBy": "Rejected by {name} on {date}.",
  "projects.fasi.gate.comment": "Reason: “{text}”",
  "projects.fasi.gate.sponsor": "Usually the project sponsor decides: {names}.",
  "projects.fasi.gate.noSponsor":
    "Usually the project sponsor decides, and none is set yet: add one among the project's people.",
  "projects.fasi.gate.missingDocs": {
    one: "Before asking for approval this document must be completed:",
    other: "Before asking for approval these {count} documents must be completed:",
  },
  "projects.fasi.gate.ask": "Request the gate approval",
  "projects.fasi.gate.askAgain": "Request the approval again",
  "projects.fasi.gate.label": "Gate",
  "projects.fasi.editHint":
    "Here you change the plan: name, position, gate. To move forward, request the gate approval from the phase.",
  "projects.fasi.current": "current",
  "projects.fasi.gate.after": "Requested after “{name}” is approved.",
  "projects.fasi.gate.since": { one: "Waiting for {count} day", other: "Waiting for {count} days" },
  "projects.fasi.gate.sinceToday": "Waiting since today",
  "projects.fasi.gate.meeting": "{body}: meeting on {date}",
  "projects.fasi.gate.noMeeting": "{body}: no meeting booked",
  "projects.fasi.gate.openMeeting": "{body} decides: next meeting on {date}.",
  "projects.fasi.gate.openNoMeeting": "{body} decides: no meeting planned, one must be booked.",
  "projects.fasi.gate.members": "Members: {names}.",
  "projects.fasi.offModel.title": "Turn off the gate required by the template",
  "projects.fasi.offModel.help":
    "The plan template requires this gate. You can turn it off, but you must say why: the reason stays in the log.",
  "projects.fasi.offModel.helpPending":
    "The plan template requires this gate. You can turn it off, but you must say why, and the approval in progress is cancelled: the reason stays in the log.",
  "projects.fasi.offModel.why": "Why are you turning it off",
  "projects.fasi.offModel.go": "Turn off the gate",
} satisfies Translation<typeof it>;

// Traduzione inglese di it/errors-access.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/errors-access";

export default {
  "errors.admin.no_lasting_admin": "Not allowed: at least one active administrator must have no expiry.",
  "errors.access.expiry_self": "You can't set an expiry on your own access: another administrator does it.",
  "errors.access.closed": "The campaign is closed: it can no longer change.",
  "errors.access.not_draft": "This is only possible in a draft: the campaign has already been launched.",
  "errors.access.not_open": "This is only possible in open campaigns.",
  "errors.access.self_review": "Nobody reviews their own access: the item goes to another reviewer.",
  "errors.access.already_applied": "The revocation has already taken effect: the decision can't change.",
  "errors.access.gone": "The access is already gone.",
  "errors.validation.assignment.role": "Role not found.",
  "errors.validation.assignment.unit_scope": "This role can't be assigned on a unit.",
  "errors.validation.assignment.holder": "Choose an active person, a group or a unit.",
  "errors.validation.assignment.dates": "Invalid dates: the end can't come before the start.",
  "errors.validation.assignment.reason": "Write the reason for the assignment.",
  "errors.validation.sponsor_opener":
    "The person who opened the request can't be its sponsor, because they would approve the budget they ask for. Choose someone else. An administrator can allow it in Configuration → People → Roles.",
  "errors.validation.sponsor_self":
    "You can't name yourself sponsor of someone else's request: the person who opened it, a colleague or an administrator does it.",
  "errors.validation.assignment.self_through":
    "You belong to the chosen group or department, and would receive a permission you don't have today. Choose people one by one, or ask an administrator.",
  "errors.validation.assignment.self":
    "You can't give yourself an assignment: someone above you or an administrator does it.",
  "errors.validation.share.level": "Choose whether the unit can view or collaborate.",
  "errors.validation.share.reason": "Write the reason.",
  "errors.validation.share.unit": "Choose an active organisation unit other than the owning one.",
  "errors.validation.access.account_invalid":
    "The account at row {row} has no identifier or has fields that are too long.",
  "errors.validation.access.application": "No such application in the catalog.",
  "errors.validation.access.bad_date": "Invalid date: use YYYY-MM-DD.",
  "errors.validation.access.controls": "At most 50 controls.",
  "errors.validation.access.csv_encoding": "The file must be UTF-8.",
  "errors.validation.access.csv_header": "The CSV needs a header with the account (user) or email column.",
  "errors.validation.access.decision": "Choose whether to keep or revoke.",
  "errors.validation.access.due_past": "The due date must be today or later.",
  "errors.validation.access.empty": "There is no access to review in the scope.",
  "errors.validation.access.evidence_days": "Evidence validity goes from 1 to 1095 days.",
  "errors.validation.access.expiry_past": "The expiry must be in the future.",
  "errors.validation.access.expiry_too_far": "The expiry can be at most five years away.",
  "errors.validation.access.import_empty":
    "An empty full import would remove every account: use “additions and changes only” or check the file.",
  "errors.validation.access.import_mode": "Invalid import mode.",
  "errors.validation.access.items": "Choose between 1 and 5000 items.",
  "errors.validation.access.kind": "Choose what to review: Regia or the applications.",
  "errors.validation.access.launched":
    "Scope and reviewers are chosen before launching: now reassign the items instead.",
  "errors.validation.access.no_accounts": "The application {application} has no imported accounts: import them first.",
  "errors.validation.access.no_applications": "Choose at least one application.",
  "errors.validation.access.no_parts": "Choose what to review.",
  "errors.validation.access.note_required": "Write the reason.",
  "errors.validation.access.part": "Invalid campaign item kind.",
  "errors.validation.access.reminder_days": "Reminder every 1 to 60 days.",
  "errors.validation.access.reviewer": "The reviewer doesn't exist or isn't active.",
  "errors.validation.access.reviewer_key": "Reviewers are chosen per group, role, application or for external people.",
  "errors.validation.access.scope_id": "No such role or group.",
  "errors.validation.access.title": "A title is required, at most 200 characters.",
  "errors.validation.access.too_many": "Too many items for one campaign: narrow the scope.",
  "errors.validation.access.too_many_accounts": "At most 50,000 accounts per import.",
  "errors.validation.access.undecided": "At closing undecided items are kept or revoked.",

  "errors.validation.audit.conclusion_invalid": "Conclusion not allowed: reviewed or to clarify.",
  "errors.validation.audit.control_not_in_scope": "The control is not in the scope of the engagement.",
  "errors.validation.audit.engagement_closed": "The engagement is closed: nothing more can be added.",
  "errors.validation.audit.evidence_not_found": "No such evidence: check the key.",
  "errors.validation.audit.finding_closed": "The finding is already closed.",
  "errors.validation.audit.framework_unknown": "The framework does not exist.",
  "errors.validation.audit.no_assignee": "The control has no owner: say who to ask for the evidence.",
  "errors.validation.audit.note_required":
    "Write a note: it is needed for a non-compliant or to-clarify outcome and to close a finding.",
  "errors.validation.audit.outcome_invalid": "Outcome not allowed: compliant, non-compliant or to clarify.",
  "errors.validation.audit.period_invalid": "The end of the period is before the start.",
  "errors.validation.audit.plan_required": "Write the action plan.",
  "errors.validation.audit.request_not_open": "The request is no longer open.",
  "errors.validation.audit.response_required": "Write a reply or give a link or an evidence item.",
  "errors.validation.audit.sample_empty": "The control has no evidence in the period to sample.",
  "errors.validation.audit.sample_size_invalid": "The sample size is from 1 to 200.",
  "errors.validation.audit.severity_invalid": "Severity not allowed: low, medium, high or critical.",

  "errors.validation.who_approves.if_invalid": "Rule {rule} has a condition that cannot be understood: {error}",
  "errors.validation.who_approves.if_order":
    "Rule {rule} never applies: an earlier rule without a condition already covers every case. Put it last.",
  "errors.validation.who_approves.if_uncovered": "The last rule must apply to everything else: remove its condition.",

  "errors.validation.who_approves.independent":
    "For independent review choose a project phase step requiring one signature from people, groups or roles.",
  "errors.approval.policy_changed":
    "Someone else changed who approves while you were working: reload the page and make your change again.",
  "errors.validation.who_approves.rules_count": "Between 1 and {max} thresholds are needed.",
  "errors.validation.who_approves.no_thresholds": "No thresholds here: a single list of steps always applies.",
  "errors.validation.who_approves.threshold_kind":
    "Threshold {rule}: thresholds here are written on another value (the amount or the risk level).",
  "errors.validation.who_approves.threshold_empty": "Threshold {rule}: no value triggers it.",
  "errors.validation.who_approves.no_steps": "Threshold {rule}: at least one approval step is needed.",
  "errors.validation.who_approves.automatic_area":
    "Rule {rule}: “No signature” can be chosen only for project phase gates.",
  "errors.validation.who_approves.automatic_steps":
    "Rule {rule}: with “No signature” nobody is listed to sign. Choose one of the two.",
  "errors.validation.who_approves.too_many_steps": "Threshold {rule}: at most {max} steps.",
  "errors.validation.who_approves.step_empty":
    "Threshold {rule}, step {step}: choose 1 to {max} people, roles or bodies.",
  "errors.validation.who_approves.approver_choice":
    "Threshold {rule}, step {step}: each approver is a person, a role or a body.",
  "errors.validation.who_approves.role_unknown": "Threshold {rule}, step {step}: the role “{role}” no longer exists.",
  "errors.validation.who_approves.body_unknown": "Threshold {rule}, step {step}: no active body “{body}”.",
  "errors.validation.who_approves.member_unknown":
    "Threshold {rule}, step {step}: the chosen person is missing or not active.",
  "errors.validation.who_approves.threshold_order":
    "Threshold {rule} never applies: the ones before already cover its values. Put them in increasing order.",
  "errors.validation.who_approves.uncovered":
    "Some values have no threshold: the last one must cover everything else (“Above”).",
  "errors.validation.who_approves.outcome_phase": "The stage “{phase}” does not exist in the process.",
  "errors.validation.who_approves.stage_not_creatable": "This approval flow cannot be created here ({stage}).",

  "errors.validation.who_can.perm": "Unknown permission: we cannot say who has it.",

  "errors.validation.devsecops.campaign_closed_edit": "A closed campaign cannot be edited: open a new one.",
  "errors.validation.risk.fix_reason": "Explain why you are correcting: it stays in the history.",
  "errors.validation.risk.fix_not_sent": "Only a recorded submission can be corrected.",
  "errors.validation.risk.fix_nothing": "Nothing changed: edit the date, reference or channel.",
  "errors.validation.risk.reopen_not_waived": "You can only go back from a notice declared not due.",
  "errors.validation.problems.not_work": "Link team work: a task, story, bug or epic.",
  "errors.validation.problems.already_linked": "This work is already linked to the problem.",
  "errors.validation.problems.unlink_not_work": "Only the link to a piece of work can be removed.",
  "errors.validation.grc.evidence_auto_locked": "Automatic evidence cannot be edited: whoever sends it sends it again.",
  "errors.validation.grc.evidence_signed_locked":
    "The evidence is already approved and signed: revoke it and upload the right one.",
  "errors.validation.grc.evidence_closed_locked": "Rejected or revoked evidence cannot be edited: upload new evidence.",
  "errors.validation.grc.evidence_nothing": "Nothing changed.",
  "errors.validation.audit.control_has_work": {
    one: "{count} control already has samples, reviews, requests or findings: it cannot be removed from the engagement.",
    other:
      "{count} controls already have samples, reviews, requests or findings: they cannot be removed from the engagement.",
  },
  "errors.validation.audit.nothing_changed": "Nothing changed.",

  "errors.admin.escalation":
    "Not allowed: it needs permissions you don't have. You can only grant (and remove) roles you hold.",
  "errors.group.idp_managed":
    "The group is governed by the company IdP: membership is changed in the IdP, not in Regia.",
  "errors.group.unit_managed": "The people in this group come from a department: add or remove them there.",
  "errors.group.unit_admin":
    "A group that administers the organization cannot take its people from a department: whoever runs the department would decide who administers.",
  "errors.validation.idp.claim": "Invalid field name or path. Examples: groups, realm_access.roles, groups[].name.",
  "errors.validation.groups.csv_empty": "The file is empty or cannot be read.",
  "errors.validation.groups.csv_header": "The first row needs the “group” column.",
  "errors.validation.groups.csv_row": "Row {row} of the file cannot be read.",
  "errors.validation.groups.csv_too_many": "At most {max} groups per file.",
  "errors.validation.groups.csv_changed": "The file is different from the one previewed: choose it again.",
  "errors.validation.groups.csv_errors": "There are rows with errors: fix the file and choose it again.",
  "errors.validation.groups.name_missing": "The group name is missing.",
  "errors.validation.groups.two_sources": "Choose only one source: corporate group or department.",
  "errors.validation.groups.role_unknown": "There is no role called “{role}”.",
  "errors.validation.groups.unit_unknown": "There is no department called “{unit}”.",
  "errors.idp.group_scim": "The group comes from SCIM: the IdP removes it.",
  "errors.idp.mapping_exists": "The mapping already exists.",
  "errors.scim.too_many_tokens": "At most 5 active SCIM tokens: revoke one.",

  "errors.oauth.request_not_found": "The connection request does not exist or has expired: start again from the app.",
  "errors.oauth.disabled": "Connecting apps with OAuth is turned off on this instance.",
  "errors.oauth.tenant_unavailable": "Connecting apps is not available in this organization.",
  "errors.oauth.csrf": "The consent form is not valid: reload the page.",
  "errors.oauth.too_many_grants": "You already have 50 connected apps: disconnect some of them from your profile.",
  "errors.oauth.grant_not_found": "The connected app does not exist or is already disconnected.",
  "errors.oauth.invalid_request": "The connection request is not valid: start again from the app.",
  "errors.oauth.client_not_found": "The app does not exist or is already revoked.",

  "errors.validation.privacy.name_required": "Give the processing activity a name.",
  "errors.validation.privacy.dpia_approved": "The DPIA is approved: reopen it to edit it.",
  "errors.validation.privacy.dpia_incomplete": "To send it to review, fill in the description and the risk assessment.",
  "errors.validation.privacy.dpia_opinion_required": "To approve it, the DPO's opinion is required.",
  "errors.validation.privacy.dpia_transition": "You can't move from this status to the requested one.",
  "errors.validation.privacy.reason_required": "Say why the notification is not required.",
  "errors.validation.privacy.notified_future": "The notification can't be in the future.",

  "errors.validation.projects.request_origin_started":
    "Request {request} started the project and {count} work packages created from its impacts are already under way: it cannot be removed.",
  "errors.validation.projects.removal_asked": "{key} already asks to remove this item: wait for the decision.",
  "errors.validation.projects.removal_change_open":
    "The project already has an open change ({key}): wait for the decision or withdraw it, then remove the item.",
  "errors.validation.projects.item_has_proofs":
    "There are progress claims or delivered deliverables: it cannot be deleted, cancel it from the header.",
  "errors.validation.projects.deliverable_edit_status":
    "Only a deliverable that is still to be delivered can be edited.",
  "errors.validation.work.epic_already_here": "Epic {epic} already belongs to this work package.",
  "errors.validation.work.epic_other_wp":
    "Epic {epic} already belongs to work package {work_package}: detach it from there first.",
  "errors.validation.work.epic_has_parent": "Epic {epic} already depends on {parent}.",
  "errors.validation.work.epic_detach_impact": "Epic {epic} comes from the request's impact: it cannot be detached.",
  "errors.validation.work.epic_confidential": "A confidential item cannot be linked: ask the administrator.",
  "errors.validation.docplan.author_one": "Choose a person or a group.",
  "errors.validation.docplan.author_status": "The author can be changed until the document is approved.",
  "errors.validation.docplan.author_inactive": "This person is not active: choose someone else.",
  "errors.validation.docplan.author_group": "The group does not exist.",

  "errors.four_eyes.closed": "The change has already been decided or withdrawn.",
  "errors.four_eyes.stale":
    "The object changed after this change was prepared, so it is no longer valid. Prepare it again.",
  "errors.validation.four_eyes.kind": "This sensitive change does not exist.",
  "errors.validation.four_eyes.payload": "The proposal cannot be read. Prepare it again.",

  "errors.validation.config_owners.area": "Choose a valid area.",
  "errors.validation.config_owners.kind": "This area does not have that type of object.",
  "errors.validation.config_owners.key": "Choose an object, or leave the whole area.",
  "errors.validation.config_owners.owner": "Choose a group, a person or a unit, only one.",

  "errors.validation.confidential_inherited": "The confidentiality comes from the parent request: change it there.",
  "errors.validation.group_not_found": "The group you chose doesn't exist.",

  "errors.validation.stakeholders.not_appointer":
    "Only the people named in the role's configuration (and the administrator) can assign this role.",

  "errors.validation.stakeholder_holder": "Choose a person or a group.",
  "errors.validation.stakeholder_confidential":
    "The request has restricted access and the person you chose does not see it: add them to «Who sees it» first.",

  "errors.validation.delegation.self": "You can't be your own substitute: choose someone else.",
  "errors.validation.delegation.member_inactive": "{name} is not active in Regia: choose someone else.",
  "errors.validation.delegation.not_eligible":
    "{name} can't be a substitute: they only use the portal or are a service account.",
  "errors.validation.delegation.dates": "The last day comes before the first: check the dates.",
  "errors.validation.delegation.past": "The period is already over: choose dates from today onwards.",
  "errors.validation.delegation.too_long": "The period is too long: one year at most ({max} days).",
  "errors.validation.delegation.overlap":
    "There is already a substitute on those days: {name}, from {from} to {to}. Revoke it or change the dates.",
  "errors.validation.delegation.cycle":
    "{name} is away from {from} to {to} and their substitute is the very person now going away: two people can't substitute for each other in the same period.",
  "errors.validation.delegation.chain":
    "{name} is away from {from} to {to} ({substitute} substitutes for them): choose someone else or change the dates.",
  "errors.validation.delegation.ended": "This substitution is already over: there is nothing to revoke.",
} satisfies Translation<typeof it>;

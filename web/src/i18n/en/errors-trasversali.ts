import type { Translation } from "../types";
import type it from "../it/errors-trasversali";

export default {
  "errors.validation.element.closed": "{key} is closed: reopen it to edit it.",

  // Errors of the work package delivery mode (accordatura B, see it/errors-accordatura-b.ts).
  "errors.validation.projects.mode_locked_epic":
    "The work package already has an epic on the board: the delivery mode cannot be changed.",
  "errors.validation.projects.mode_locked_activities":
    "The work package already has activities: the delivery mode cannot be changed.",

  "errors.validation.element.in_approval": "{key} is in approval: to edit it, withdraw the approval request.",

  // Errors of the single budget (accordatura 2 B, see it/errors-accordatura2-b.ts).
  "errors.validation.finance.allocation_wrong_node":
    "The allocation must be the node of the budget's item or of a unit, in a period of the same fiscal year.",

  "errors.validation.devsecops.service_unknown": "Unknown service: {service}.",
  "errors.validation.devsecops.change_other_request": "Change {change} is already linked to another request.",
  "errors.validation.devsecops.plan_duplicate": "There is already a planned release {version} in {environment}.",
  "errors.validation.devsecops.asset_release_duplicate":
    "{asset} already has a release with change {change}: edit that one.",
  "errors.validation.devsecops.asset_release_empty": "Choose at least one application that goes out.",
  "errors.validation.devsecops.asset_version_required": "Enter the version of {name}, or remove it from the release.",
  "errors.validation.devsecops.not_in_asset": "Not part of the asset: {name}.",
  "errors.validation.devsecops.plan_not_open":
    "The release is no longer planned: it has already arrived from the pipeline or was cancelled.",
  "errors.validation.devsecops.window_order": "The window must end after it starts.",
  "errors.validation.devsecops.item_already_linked": "{key} has already been added by hand to this release.",
  "errors.validation.devsecops.cert_no_releases":
    "Change {change} has no release yet, neither from the pipeline nor planned: there is nothing to certify.",
  "errors.validation.devsecops.asset_release_out":
    "Part of the release is already out: the change can no longer be replaced.",

  "errors.validation.report.ask_update_no_manager":
    "There is no PM to ask for an update: add one among the people involved.",
  "errors.validation.report.ask_update_self": "You would be asking yourself: update the status report directly.",
  "errors.validation.report.ask_update_recent": "You already asked for an update in the last hour.",

  // Errors for withdrawing and reminding approvals, demand data and “Who approves” (usability review, first wave).
  "errors.validation.approval.role_missing":
    "{type} {key} has no “{role}”: assign it in People and roles before asking for approval.",
  "errors.validation.approval.withdraw_subject":
    "This approval can't be withdrawn here: use the command on its own page.",
  "errors.validation.approval.reminded_recently":
    "A reminder for this decision was sent in the last few hours: try again tomorrow.",
  "errors.validation.demand.reason_mandatory":
    "Write why the regulatory obligation changes: it moves the request in the ranking and stays in the history.",
  "errors.validation.demand.reason_after_approval": "The request is already approved: write why the estimate changes.",
  "errors.validation.chi_approva.due_days": "The deadline goes from 0 (none) to {max} business days.",

  // Errors of the polish after the fourth wave (see it/errors-rifiniture.ts).
  "errors.validation.stakeholder_reason":
    "Say why you are changing or removing the role: the reason stays in the history.",
  "errors.validation.transition_warning_reason":
    "To go ahead despite the warnings, say why: the reason stays in the history.",

  // Errors for “everyone or one” signatures, a group as approver and a missing role on a document (K1 and K9, 10 Dec 2026).
  "errors.validation.approval.already_signed":
    "You have already signed this step: the other people still have to sign.",
  "errors.validation.approval.group_gone":
    "The group that must approve no longer exists: change who approves in “Who approves”.",
  "errors.validation.approval.group_empty":
    "The group “{group}” has no active members: add some in “People and groups” or change who approves in “Who approves”.",
  "errors.validation.approval.role_missing_control":
    "{type} {key} has no “{role}”: choose it in “More → Controlled document” before asking for approval.",
  "errors.validation.approval.role_unassignable":
    "{type} {key}: the step asks for “{role}”, which can't be assigned on a document. Whoever manages approvals can change the step in “Who approves”, for example by picking a group.",
  "errors.validation.chi_approva.group_unknown": "Threshold {rule}, step {step}: the chosen group does not exist.",
  "errors.validation.chi_approva.step_mode":
    "Threshold {rule}, step {step}: choose whether everyone must sign or one is enough.",

  "errors.validation.budget.ask_approved": "The budget is already approved: there is no need to ask finance for it.",

  // Fourth usability wave (4B) messages: reported risks, handover, element deletion and team archiving.
  "errors.validation.risk.report_fields":
    "Whoever reports a risk gives title, description, category, inherent assessment and what is exposed: the risk manager decides owner, residual risk and treatment.",
  "errors.validation.risk.report_controls": "The risk manager links the controls that mitigate the risk.",
  "errors.validation.handover.to": "Choose another active person to hand over to.",
  "errors.validation.element.delete_type": "{type} can't be deleted here: close it through its process.",
  "errors.validation.element.delete_history": "{key} has a history: it can't be deleted, close it through its process.",
  "errors.validation.team.archive_apps": {
    one: "The team owns {count} application: move it to another team first.",
    other: "The team owns {count} applications: move them to another team first.",
  },
} satisfies Translation<typeof it>;

import type { Translation } from "../types";
import type it from "../it/errors-demand";

export default {
  "errors.validation.coinvolgi.nothing": "Choose what the team does: an opinion, some work, or both.",
  "errors.validation.coinvolgi.process_type": "Choose the process of a request type.",
  "errors.validation.coinvolgi.draft_open":
    "The process has an unpublished draft: publish or discard it, then try again.",
  "errors.validation.coinvolgi.no_version": "The process has no published version yet.",
  "errors.validation.coinvolgi.new_team_forbidden":
    "Creating a new team requires permission to edit the architecture: choose a team that already exists.",
  "errors.validation.coinvolgi.phase_unknown": 'The phase "{phase}" does not exist in the process.',

  // Errors of the reads per module (see it/errors-letture.ts).
  "errors.element.read_denied.risk":
    "You only see this risk in brief: opening it takes the “View risks” permission. Ask your organization's administrator.",
  "errors.element.read_denied.incident":
    "You only see this incident in brief: opening it takes the “View incidents” permission. Ask your organization's administrator.",
  "errors.element.read_denied.ict_provider":
    "You only see this provider's name: opening its page and contracts takes the “View providers and contracts” permission. Ask your organization's administrator.",
  "errors.element.read_denied":
    "You only see this item in brief: opening it takes the {perm} permission. Ask your organization's administrator.",
  "errors.auth.portal_only": "This page is not part of the portal.",

  // Errors of the clarifications (C11, C12, C13).
  "errors.validation.report.clarify_closed": "The request is closed: there is nothing left to clarify.",
  "errors.validation.report.clarify_answered": "You have already answered this question.",
  "errors.validation.report.return_none": "The request was not sent back: there is no question to answer.",

  "errors.validation.portal.sponsor_member": "Choose an active person as sponsor.",
  "errors.validation.portal.sponsor_mode": "The sponsor choice is not valid.",
  "errors.validation.portal.edit_not_draft":
    "The request can be edited from the portal only until it has been taken on.",

  "errors.validation.portal.entry_text_limits":
    "In the entry the name is 1 to 80 characters, the description up to 400 and the category up to 60.",
  "errors.validation.portal.entry_key_taken": "An entry with the key “{key}” already exists.",
  "errors.validation.portal.group_unknown": "The chosen group does not exist.",
  "errors.validation.portal.nothing_to_publish": "There are no changes to publish.",
  "errors.validation.portal.form_text_limits": "A text in the form is too long (at most {max} characters).",
  "errors.validation.portal.form_too_many_steps": "The form can have at most {max} steps.",
  "errors.validation.portal.form_field_unknown": "The field “{field}” cannot be used in this entry.",
  "errors.validation.portal.form_field_repeated": "The field “{field}” appears twice in the form.",
  "errors.validation.portal.condition_invalid": "The condition of “{field}” is not valid.",
  "errors.validation.portal.route_too_many": "There can be at most {max} routing rules.",
  "errors.validation.portal.route_priority_invalid": "In rule {rule} the priority is not valid.",
  "errors.validation.portal.route_target_required": "In rule {rule} give the role and either a team or a group.",
  "errors.validation.portal.route_role_unknown": "In rule {rule} the chosen role does not exist.",
  "errors.validation.portal.route_target_unknown": "In rule {rule} the chosen team or group does not exist.",
  "errors.validation.portal.field_required": "The field “{field}” is required.",
  "errors.validation.portal.support_text": "Write a line saying you have the same need.",
  "errors.validation.portal.too_many_files": "At most {max} attachments per request.",

  "errors.validation.approval.reassign_reason":
    "Write why you are reassigning the step: it stays in the request history.",
  "errors.validation.approval.reassign_closed":
    "The step has already been decided or the request is closed: it cannot be reassigned.",
  "errors.validation.approval.reassign_member": "Choose an active person in the organization (not a portal-only user).",
  "errors.validation.approval.reassign_requester":
    "Whoever asked for the approval cannot decide it: choose someone else.",
  "errors.validation.approval.reassign_same": "The step already belongs to this person.",
  "errors.validation.approval.reassign_excluded":
    "This person asked for the approval or already decided another step of it: choose someone else.",

  // The request frozen after it enters the portfolio (internal/modules/demand/congelata.go).
  "errors.validation.demand.frozen":
    "The request is in the portfolio: only the budget can change. To change the scope, raise a change request on the project.",

  // Errors of "I no longer need it" (C16) and "Propose to the committee" (C33).
  "errors.validation.report.close_already_closed": "The request is already closed.",
  "errors.validation.report.close_withdraw_direct":
    "From this phase you can withdraw the request yourself: no need to ask.",
  "errors.validation.report.close_already_asked": "You already asked to close it: wait for the reply.",
  "errors.validation.report.close_answered": "The closing request has already been decided.",
  "errors.validation.report.close_not_possible":
    "From this phase the request cannot be closed with a step: reply to the requester.",
  "errors.validation.report.nudge_no_follower":
    "The request has no follower yet: we will let you know when it is taken on.",
  "errors.validation.report.nudge_recent": "You already nudged in the last 24 hours: try again tomorrow.",
  "errors.validation.governance.proposal_no_officer":
    "“{body}” has neither a secretary nor a chair: set one in the body's configuration.",
  "errors.validation.governance.proposal_no_meeting":
    "“{body}” has no meetings scheduled: set one in the bodies calendar.",
  "errors.validation.governance.proposal_open":
    "{body}: the request has already been proposed and waits for the secretary.",
  "errors.validation.governance.proposal_closed": "The proposal has already been handled.",

  // Validation messages for returning to the request and for the free condition without a single type in "Who approves".
  "errors.validation.ritorno.phase_unknown": 'The phase "{phase}" does not exist in the request\'s process.',
  "errors.validation.ritorno.project_closed": "The project is already closed or cancelled.",
  "errors.validation.ritorno.not_configured":
    "Returning to the request is not set up: in the portal settings choose the phase the request goes back to for the business.",
  "errors.validation.ritorno.no_request": "The project has no open request to go back to.",
  "errors.validation.ritorno.request_closed": "The request is already closed.",
  "errors.validation.ritorno.already_open":
    "The request has already gone back to the business and is waiting for its decision.",
  "errors.validation.ritorno.transition_missing":
    'The process does not allow the move from "{from}" to "{to}": add it as a system transition or choose another phase.',
  "errors.validation.ritorno.nothing_to_decide": "The request is not waiting for any decision.",
  "errors.validation.ritorno.approval_phase_missing": 'The request\'s process has no "Approvazione" phase.',
  "errors.validation.ritorno.project_cannot_cancel": "The project's process has no cancellation phase.",
  "errors.validation.ritorno.decision_pending":
    "The request is waiting for the business's decision: the business decides on closing from the portal.",
  "errors.validation.chi_approva.if_fact_not_common":
    'Rule {rule}: the data "{fact}" is not in every item being decided on. Choose among the common data.',

  // Vulnerability triage errors and audit log (VEX statements, internal/modules/devsecops/vulnvex.go).
  "errors.validation.devsecops.vex_cve":
    "Invalid identifier: enter the CVE (e.g. CVE-2024-3094) or the advisory (GHSA-…).",
  "errors.validation.devsecops.vex_until_past": "The statement's expiry must be in the future.",
  "errors.validation.devsecops.vex_too_long": "A statement lasts at most one year, then it is reviewed.",
  "errors.validation.devsecops.vex_application": "Choose an application from the catalogue.",
  "errors.validation.devsecops.vex_duplicate":
    "A statement is already in force for this CVE with the same package and application: withdraw it first.",
  "errors.validation.devsecops.vex_revoked": "The statement has already been withdrawn.",
  "errors.validation.devsecops.vex_security_only":
    "Only security can write a statement for all applications: choose an application of your team.",
  "errors.validation.devsecops.vex_not_lead":
    "You can only declare for the applications of the team you lead; for the others ask security.",
  "errors.validation.devsecops.join_self": "You cannot join an application with itself.",
  "errors.validation.devsecops.join_third_party": "Only third-party applications can be joined.",
  "errors.validation.devsecops.join_confidential": "The applications to join must have the same confidentiality.",

  // Errors of administrator actions on someone else's behalf (internal/engine/ufficio.go).
  "errors.validation.by_admin_reason":
    "You are acting as administrator: write why. It stays in the history and whoever had to act reads it.",

  // Messaggi di validazione dei campi di uscita e della forzatura dell'esito.
  "errors.validation.reviews.outcome_override_reason":
    "The questionnaire suggested a different outcome: write in the reason why you change it.",
  "errors.validation.reviews.output_too_many": "Too many fields to write: 20 at most.",
  "errors.validation.reviews.output_field_unknown":
    "The field “{field}” does not belong to an item this review applies to.",
  "errors.validation.reviews.output_field_repeated": "The field “{field}” is written by two entries: keep one.",
  "errors.validation.reviews.output_source_invalid":
    "Where to take the value from is not valid: choose the outcome, the score, the percentage or an answer.",
  "errors.validation.reviews.output_numeric":
    "The score is written in a numeric field or in a choice field with bands: “{field}” is neither.",
  "errors.validation.reviews.output_no_options": "The field “{field}” has no options: remove the translation.",
  "errors.validation.reviews.output_map_required": "The field “{field}” is a choice field: say which option to write.",
  "errors.validation.reviews.output_option_unknown": "“{option}” is not an option of the field “{field}”.",
  "errors.validation.reviews.output_outcome_unknown":
    "The outcome “{outcome}” is not one of this review type's outcomes.",
  "errors.validation.reviews.output_band_invalid": "The band “{band}” must be a number: the lowest value of the band.",
  "errors.validation.rule.review_unknown": "The review type of the “a review is concluded” event does not exist.",

  // Errors of the disagreement on a review outcome.
  "errors.validation.reviews.dispute_not_concluded":
    "A disagreement is opened on the outcome of a concluded review that is still in force.",
  "errors.validation.reviews.dispute_open": "The disagreement is already open: it waits for the level above to decide.",
  "errors.validation.reviews.dispute_decided":
    "The level above has already decided on the disagreement. To redo the review, open a new one.",
  "errors.validation.reviews.dispute_subject_closed":
    "The request or project is closed: the outcome is no longer open to discussion.",
  "errors.validation.reviews.dispute_none": "There is no disagreement to decide on this review.",

  "errors.validation.requirements.wp_not_of_project": "The work package is not part of this project.",
  "errors.validation.reviews.output_answer_type":
    "The field “{field}” is not compatible with the question “{question}”.",
  "errors.validation.reviews.output_answer_unknown":
    "The question “{question}” does not exist in the published template.",
  "errors.validation.reviews.revisit_none": "The assessment is not marked for review.",
} satisfies Translation<typeof it>;

// Traduzione inglese di it/errors-governance.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/errors-governance";

export default {
  "errors.validation.portfolio.scenario_name_required": "Give the scenario a name.",
  "errors.validation.portfolio.scenario_limit": "At most {max} scenarios: delete one.",
  "errors.validation.portfolio.phase_unknown": "The stage “{phase}” does not exist in the request process.",
  "errors.validation.portfolio.minutes_no_decisions":
    "No item has a decision yet. Generate the minutes after the decisions.",
  "errors.validation.portfolio.minutes_no_space": "There's no Knowledge space you can write in.",

  "errors.validation.governance.merge_same": "Choose another board to merge this one into.",
  "errors.validation.governance.merge_archived": "One of the two boards is archived: only active boards can be merged.",
  "errors.validation.governance.merge_kind": "Only boards of the same type can be merged.",
  "errors.validation.approval.body_gone":
    "The body that should decide is archived or no longer exists: change who approves in “Who approves”.",
  "errors.validation.who_approves.body_gone":
    "Threshold {rule}, step {step}: the chosen body is archived or no longer exists. Choose another one.",
  "errors.validation.who_approves.body_ambiguous":
    "Threshold {rule}, step {step}: there are {count} “{body}” bodies. Choose which one decides.",
  "errors.validation.approval.reopen_not_decided": "This step has not been decided: there is nothing to correct.",
  "errors.validation.approval.reopen_later_decided":
    "Another decision was taken after this one: the request has moved on and cannot be corrected from here.",
  "errors.validation.approval.reopen_applied":
    "The outcome of this approval has already been applied (budget or transfer): it cannot be corrected from here.",
  "errors.validation.approval.reopen_moved_on":
    "The request has already moved on (it is now in “{phase}”): to take it back use “Correct the stage”.",
  "errors.validation.approval.reopen_closed":
    "The approval request was withdrawn or cancelled: there is nothing to correct.",
  "errors.validation.governance.correct_status": "The meeting is {status}: there are no decisions to correct.",
  "errors.validation.governance.correct_undecided": "{key} has not been decided yet: record the decision.",
  "errors.validation.governance.correct_same":
    "The decision is the same: change the outcome, the note or the conditions.",

  "errors.validation.continuity.not_ready": "Continuity is not set up in this organization yet.",
  "errors.validation.continuity.bia_exists": "This capability already has BIA {key}.",
  "errors.validation.continuity.bia_locked":
    "A BIA can be edited only in Draft: use «Update» to bring it back to Draft.",
  "errors.validation.continuity.bia_incomplete": "To proceed, the impact grid must be full and the RTO and RPO set.",
  "errors.validation.continuity.not_capability": "A BIA is made on a capability.",
  "errors.validation.continuity.subject_invalid": "A test concerns an application or a capability.",
  "errors.validation.continuity.test_locked": "The test is closed or cancelled: it can no longer be edited.",
  "errors.validation.continuity.test_type": "This test type is not in the configuration.",
  "errors.validation.continuity.outcome":
    "Invalid outcome or findings: an outcome and an execution date are needed and, if the test has findings or failed, at least one finding.",
  "errors.validation.continuity.config": "The configuration is not valid: check names, keys, levels and horizons.",
  "errors.validation.continuity.plan_page": "The plan must be a document page.",
  "errors.validation.continuity.plan_target": "A plan is linked to a capability or an application.",
  "errors.validation.continuity.version_conflict":
    "Someone saved the configuration in the meantime: reload and try again.",

  "errors.validation.grc.proposal_decision_invalid": "Decision not allowed: confirm or do not confirm.",
  "errors.validation.grc.proposal_not_available": "The system has no proposal to decide for this control.",
  "errors.validation.grc.proposal_note_required": "Explain why you do not confirm the proposal.",
  "errors.validation.grc.rule_condition_invalid": "Invalid condition: {detail}",
  "errors.validation.grc.rule_empty": "Write at least one condition, “effective if” or “at risk if”.",
  "errors.validation.grc.rule_fact_unknown": "The data “{fact}” does not exist for effectiveness rules.",
  "errors.validation.grc.rule_source_invalid": "The source “{source}” is not allowed.",

  "errors.validation.waivers.condition_invalid": "The class condition is not valid: {error}",
  "errors.validation.waivers.max_renewals":
    "This class allows at most {max} renewals and {used} have been used: a new request is needed.",
  "errors.validation.waivers.renew_stage": "Only a waiver or exception in force, or recently expired, can be renewed.",
  "errors.validation.waivers.renew_window":
    "Renew in the last {notice} days of validity or up to {grace} days after expiry.",
  "errors.validation.waivers.renew_pending": "A renewal is already in progress.",
  "errors.validation.waivers.renew_no_findings":
    "All the vulnerabilities are already closed: there is nothing to renew.",
  "errors.validation.waivers.plan_severity": "A remediation plan is for high or critical vulnerabilities.",
  "errors.validation.waivers.plan_critical":
    "For critical vulnerabilities you need a waiver class that allows the remediation plan.",
  "errors.validation.waivers.plan_steps": "A remediation plan has 1 to 20 steps.",
  "errors.validation.waivers.steps_only_plan": "Steps only apply to a remediation plan.",
  "errors.validation.waivers.step_action": "Step {step}: say what will be done.",
  "errors.validation.waivers.step_due": "Step {step}: say by when.",
  "errors.validation.waivers.step_due_range":
    "Step {step}: the due date cannot be after the plan's target date ({until}).",
  "errors.validation.waivers.plan_not_active": "Steps are marked done when the plan is in force.",

  "errors.perimeter.outside": "This page is not available to supplier people.",
  "errors.perimeter.not_supplier": "The portal is for supplier people.",
  "errors.validation.supplier_exists": "A supplier with this name already exists.",
  "errors.validation.supplier_archived": "The supplier is archived: reactivate it first.",
  "errors.validation.supplier_application": "Choose an application from the catalogue.",
  "errors.validation.supplier_ends_on": "The assignment needs an end date.",
  "errors.validation.supplier_period": "The end must be after the start, at most one year later.",
  "errors.validation.supplier_assigned":
    "The application is already assigned to this supplier: revoke the current assignment to change its dates.",
  "errors.validation.supplier_action": "Action not available to suppliers.",
  "errors.validation.supplier_work.no_space": "The application has no work space yet where defects can be created.",
  "errors.validation.supplier_no_roles":
    "A supplier person gets no roles or groups: they only see the applications assigned to their supplier.",

  "errors.validation.indicators.measure_required": "Choose the measure.",
  "errors.validation.indicators.measure_unknown": "The measure “{measure}” is not in this installation's catalogue.",
  "errors.validation.indicators.param_invalid": "The value of the parameter “{param}” is not one of the allowed ones.",
  "errors.validation.indicators.query_invalid": "The search is not valid: {detail}",
  "errors.validation.indicators.key_taken": "An indicator with the key “{key}” already exists.",
  "errors.validation.indicators.key_fixed": "An indicator's key cannot be changed.",
  "errors.validation.indicators.key_invalid":
    "The key uses lowercase letters, digits and underscores and starts with a letter.",
  "errors.validation.indicators.area_invalid": "Choose a work area from the list.",
  "errors.validation.indicators.aggregate_invalid": "Choose how it is calculated: count, ratio, average or maximum.",
  "errors.validation.indicators.unit_invalid": "Choose the unit: percentage, number or days.",
  "errors.validation.indicators.period_invalid": "Choose the indicator's period.",
  "errors.validation.indicators.direction_invalid": "Say whether a higher value is better or worse.",
  "errors.validation.indicators.denominator_required": "A ratio needs a denominator: choose the measure to divide by.",
  "errors.validation.indicators.breakdown_unsupported": "This measure cannot be broken down by a field.",
  "errors.validation.indicators.threshold_range": "The threshold goes from 0 to 1000.",

  "errors.validation.process.priority_required":
    "The priority is required when the process has no condition: it applies to every item of the type.",
  "errors.validation.process.priority_negative": "The priority is a whole number, zero or positive.",
  "errors.validation.process.resume_not_needed": "The request isn't in a dead-end stage: there is nothing to enable.",
  "errors.validation.process.resume_draft_open":
    "The process has an open draft: publish or discard it from the process page, then try again.",

  "errors.validation.sandbox.not_linked": "There is no test environment linked to this organization.",
  "errors.validation.sandbox.exists": "A linked test environment already exists: enter it or recreate it.",
  "errors.validation.sandbox.in_sandbox":
    "This is already a test environment: it is created from the main organization.",
  "errors.validation.sandbox.slug_taken":
    "An organization with the test environment identifier already exists: contact the platform administrator.",
  "errors.conflict.sandbox_scorecard": "You cannot recreate the sandbox because published scorecards would be lost.",
  "errors.validation.sandbox.nothing_selected": "Choose at least one object to promote.",
  "errors.validation.sandbox.item_unknown":
    "One of the chosen objects is no longer among the differences: reload the page and choose again.",
  "errors.validation.sandbox.dependency":
    "An object needs something that is not in the main one: promote that too (usually the field or type it uses).",

  "errors.validation.rule.ref_unknown":
    "A datum chosen to compare against does not exist for this type of element: choose another datum from the list.",

  "errors.validation.rule.key_invalid": "The rule key is not valid: use lowercase letters, digits and underscores.",
  "errors.validation.rule.key_duplicate": "Two rules have the same key.",
  "errors.validation.rule.event_invalid": "The rule event is not valid: choose an event from the “When” menu.",
  "errors.validation.rule.phase_unknown": "The phase of the event does not exist in the process.",
  "errors.validation.rule.condition_invalid": "The rule's condition is not valid.",
  "errors.validation.rule.no_actions": "The rule does nothing: add at least one action.",
  "errors.validation.rule.kind_required": "Choose the type of action.",
  "errors.validation.rule.kind_invalid": "The type of action is not valid.",
  "errors.validation.rule.action_unknown": "This action is not available.",
  "errors.validation.rule.role_required": "Choose the role to assign.",
  "errors.validation.rule.target_required": "Choose a group or a member to assign the role to.",
  "errors.validation.rule.role_unknown": "The chosen role does not exist.",
  "errors.validation.rule.group_unknown": "The chosen group does not exist.",
  "errors.validation.rule.member_unknown": "The chosen member does not exist or is not active.",
  "errors.validation.rule.param_required": "An action is missing a required value.",
  "errors.validation.rule.param_invalid": "A value of an action is not valid.",
  "errors.validation.rule.review_scope":
    "This review type does not open from the elements of this process: request and impact types open from the request process, project and work package types from the project processes.",
  "errors.validation.rule.field_unknown": "The field of the “field changes” event does not belong to the item type.",
  "errors.validation.rule.date_unknown": "The date of the timed event does not belong to the item type.",
  "errors.validation.rule.phase_target_unknown":
    "The target phase of the “Change phase” action does not exist in the process.",
} satisfies Translation<typeof it>;

// Traduzione inglese di it/errors-devsecops.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/errors-devsecops";

export default {
  "errors.validation.ready_action.draft_open":
    "The process has an unpublished draft: publish or discard it, then try again.",
  "errors.validation.ready_action.no_version": "The process has no published version yet.",
  "errors.validation.ready_action.template_draft_open":
    "The questionnaire has an unpublished draft: publish or discard it, then try again.",
  "errors.validation.ready_action.template_no_version": "The questionnaire has no published version yet.",
  "errors.validation.ready_action.question_choices": "A multiple-choice question has 2 to 20 possible answers.",
  "errors.validation.ready_action.question_used":
    'It cannot be removed: "{label}" depends on this question. Change that one first.',
  "errors.validation.ready_action.question_last":
    "This is the last question of the questionnaire: a questionnaire needs at least one.",
  "errors.validation.ready_action.draft_invalid": "The draft cannot be published: fix the problems listed.",
  "errors.validation.ready_action.phase_unknown": 'The phase "{phase}" does not exist in the process.',
  "errors.validation.ready_action.field_no_step":
    'No step enters the phase "{phase}": the check would have no effect. Choose another phase.',
  "errors.validation.ready_action.back_same": "The starting phase and the target phase are the same.",
  "errors.validation.ready_action.back_exists": 'The step from "{from}" to "{to}" already exists.',
  "errors.validation.ready_action.regulation_exists": 'The requirement is already marked as applicable to "{app}".',

  "errors.validation.campagna.year_taken": "There is already a campaign for the {year} year.",
  "errors.validation.campagna.field_unknown":
    'The field "{field}" does not exist or holds several values: pick a single-value one.',
  "errors.validation.campagna.phases_required": "At least one phase is needed.",
  "errors.validation.campagna.phase_invalid":
    "Every phase needs a key (lowercase letters, digits, underscore) and a name.",
  "errors.validation.campagna.phase_unknown": 'The phase "{phase}" does not exist in the campaign.',
  "errors.validation.campagna.phase_dates": "A phase cannot end before it starts.",
  "errors.validation.campagna.collect_dates":
    "To limit sending to the collection, its dates are needed: enter them in the collection phase.",
  "errors.validation.campagna.proposal_decided":
    "The budget of this request is already approved: the proposal can no longer change.",
  "errors.validation.campagna.proposal_over":
    "You cannot give more than the request asks: to give more, change its budget.",
  "errors.validation.campagna.closed":
    "The campaign is closed and can no longer be changed. For a new snapshot, take a new baseline.",
  "errors.validation.campagna.not_open": "The campaign is not open yet.",
  "errors.validation.campagna.already_open": "The campaign is already open.",
  "errors.validation.campagna.close_too_early":
    "A campaign closes from consolidation onwards: move the phase dates or ask the organization administrator.",
  "errors.validation.campagna.early_reason": "Explain why you are closing the campaign before consolidation.",
  "errors.validation.campagna.not_closed": "The campaign is not closed.",
  "errors.validation.campagna.approval_pending": "The campaign is already waiting for a decision.",
  "errors.validation.campagna.approval_done": "The campaign is already approved.",
  "errors.validation.campagna.approval_empty": "No request is in: there is nothing to approve.",
  "errors.validation.campagna.approval_over": "It is in “{state}”: there is nothing left to start.",
  "errors.validation.campagna.approval_stopped": "It is on hold in “{state}”.",
  "errors.validation.campagna.approval_not_ready":
    "It is still in “{state}”: move it forward, the campaign's approval already counts for it.",
  "errors.validation.campagna.decider_finance":
    "Only someone who manages finance can decide alone or pick a person or a group. Pick a body.",
  "errors.validation.campagna.decider_fund": "The money of this fund is decided by its own body.",
  "errors.validation.campagna.reopen_pending": "The campaign is waiting for a decision: withdraw that request first.",
  "errors.validation.campagna.reopen_approved": "The campaign is already approved: it can't be reopened.",
  "errors.validation.campagna.reopen_sent":
    "Some budgets have already gone for approval, so the campaign can no longer be reopened. To change an amount, correct that budget.",
  "errors.validation.campagna.reopen_reason": "Explain why you are reopening the campaign.",
  "errors.validation.campagna.subgroup_without_group": "A subgroup also needs the group.",
  "errors.validation.campagna.not_a_request": "{key} is not a request.",
  "errors.validation.campagna.meeting_required": "Pick the meeting.",

  "errors.validation.devsecops.renovate_classes": "Set stability days and automerge for every criticality.",
  "errors.validation.devsecops.renovate_days": "Stability days range from 0 to {max}.",
  "errors.validation.devsecops.renovate_automerge_critical": "On critical applications no update merges by itself.",
  "errors.validation.devsecops.renovate_timezone": "Invalid time zone (for example Europe/Rome).",
  "errors.validation.devsecops.renovate_config_too_big": "The Renovate configuration file is too large.",
  "errors.validation.devsecops.updates_too_many": "At most {max} updates per submission.",
  "errors.validation.devsecops.update_ref":
    "Update {item}: the reference is required (the branch or the pull request number).",
  "errors.validation.devsecops.update_impact": "Update {item}: the impact numbers must be between 0 and {max}.",
  "errors.validation.devsecops.update_state":
    "Update {item}: the state “{state}” is not valid (open or pending_approval).",
  "errors.validation.devsecops.recipe_strategy":
    "Invalid path (lockfile, direct, parent, major, override, base_image, os_packages, remove).",
  "errors.validation.devsecops.recipe_parent": "For an indirect dependency, name the parent that brings it in.",
  "errors.validation.devsecops.campaign_subject": "Enter the CVE or the vulnerable package.",
  "errors.validation.devsecops.campaign_due": "The deadline must be between today and one year from now.",
  "errors.validation.devsecops.campaign_no_targets":
    "No service has this vulnerability to fix: there is nothing to coordinate.",
  "errors.validation.devsecops.campaign_upstream": "The upstream service does not exist.",
  "errors.validation.devsecops.campaign_closed": "The campaign is already closed.",
  "errors.validation.devsecops.campaign_close_note": {
    one: "{count} target is not closed yet: explain why you are closing anyway.",
    other: "{count} targets are not closed yet: explain why you are closing anyway.",
  },
  "errors.renovate.no_connector":
    "No connector can read or write this repository: copy the file and open the pull request by hand.",
  "errors.renovate.aligned": "The repository already has this configuration: there is nothing to propose.",
  "errors.renovate.no_write":
    "The connector is not allowed to write to the repository: copy the file and open the pull request by hand.",
  "errors.renovate.github": "GitHub did not accept the request.",

  "errors.renovate.gitea": "Gitea did not accept the request.",

  "errors.gitea.error": "Gitea returned an error.",
  "errors.gitea.unavailable": "Gitea can't be reached.",

  "errors.github_app.state": "The App creation request has expired or is not yours: start again from Regia.",
  "errors.github_app.installation":
    "The installation does not belong to any App created by Regia in this organization.",
  "errors.github_app.conversion": "GitHub did not hand over the App: try creating it again.",

  "errors.validation.devsecops.ops_engine": "This engine is not available.",
  "errors.validation.devsecops.ops_workflow":
    "Enter the workflow or pipeline file (on GitHub it lives in .github/workflows/, on Gitea in .gitea/workflows/ or .github/workflows/, and ends with .yml).",
  "errors.validation.devsecops.ops_ref": "Enter the branch the action runs on (for example main).",
  "errors.validation.devsecops.ops_integration": "Choose the engine's integration.",
  "errors.validation.devsecops.ops_sha": "Write the full file SHA (40 or 64 hexadecimal characters).",
  "errors.validation.devsecops.ops_finding_closed": "The vulnerability no longer needs fixing.",
  "errors.validation.devsecops.service_archived":
    "The service is archived: restore it in Configuration to start actions.",
  "errors.validation.devsecops.ops_no_action": "There is no allowed action of this type for this service.",
  "errors.validation.devsecops.ops_read_only": "Regia can only read here: the credential to start runs is missing.",
  "errors.validation.devsecops.ops_not_approved": "Security has not approved this action's file yet.",
  "errors.validation.devsecops.ops_production":
    "Production only goes through the release gate: Regia does not start actions in production.",
  "errors.validation.devsecops.ops_rate_service": "At most {max} requests per hour for this service: try again later.",
  "errors.validation.devsecops.ops_rate_tenant":
    "At most {max} requests per hour for the organization: try again later.",
  "errors.validation.devsecops.ops_sha_changed":
    "The workflow file has changed: security must approve it again before it can run.",
  "errors.validation.devsecops.ops_update_closed": "The update is already closed.",
  "errors.validation.devsecops.ops_update_not_pending":
    "The update is not waiting for approval: the proposal already exists or Renovate has not found it.",
  "errors.validation.devsecops.ops_checks_not_passed":
    "Only a ready proposal can be merged, with the checks passed on its latest commit.",
  "errors.validation.devsecops.ops_no_pull": "There is no open pull request on this branch.",
  "errors.validation.devsecops.ops_not_temporary":
    "Only this application's temporary environments can be shut down from here.",
  "errors.validation.devsecops.source_reason": "Enter an audit reason between 10 and 500 characters.",
  "errors.validation.devsecops.source_branch": "Enter a valid branch or leave the field blank to use the default.",
  "errors.validation.devsecops.source_repository": "Select an available repository or enter a valid public GitHub URL.",
  "errors.validation.devsecops.ops_update_branch":
    "The update's branch is not valid: Regia does not pass it to the workflow.",
  "errors.validation.devsecops.ops_closed": "The operation is already closed.",

  "errors.servicenow.service_not_found": "CMDB service not found.",
  "errors.servicenow.record_not_found": "ServiceNow incident or change not found.",
  "errors.servicenow.error": "ServiceNow returned an error.",
  "errors.servicenow.incident_linked": "This ServiceNow incident is already linked to a Regia incident.",

  "errors.sonar.project_not_found": "Sonar project not found.",
  "errors.sonar.error": "Sonar returned an error.",
} satisfies Translation<typeof it>;

// Traduzione inglese di it/errors-delivery.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/errors-delivery";

export default {
  "errors.alm.unit_not_found": "ALM unit not found.",
  "errors.alm.error": "ALM returned an error.",

  "errors.validation.field_locked":
    "“{field}” is locked: {key} is in “{phase}” and it can be changed up to “{until}”. To change it, take {key} back to “{until}” with “Correct the stage”.",
  "errors.validation.field_locked_roles":
    "“{field}” is locked: {key} is in “{phase}”. It can be corrected, giving a reason, by: {who}.",
  "errors.validation.correction_reason":
    "{key} is in “{phase}” and {field} is locked: correcting it takes a reason, which stays in the history.",
  "errors.validation.field_locked_requester":
    "{key} is already in “{phase}”: whoever opened it can edit it only when it is sent back to them in “{until}”.",
  "errors.validation.needed_by_phase":
    "“{field}” cannot be cleared: {key} is in “{phase}” and the value is needed from “{since}” onwards (check “{gate}”). You can change it; to remove it, take {key} back to “{until}” with “Correct the stage”.",
  "errors.validation.needed_always":
    "“{field}” cannot be cleared: {key} needs it from “{since}” (check “{gate}”). You can change it, not remove it.",
  "errors.validation.field_lock_no_proposal": "There is no lock proposal to decide for this type.",

  "errors.validation.cab.condition_invalid":
    'The condition is not written correctly: use "field: value", one per line.',
  "errors.validation.cab.condition_unknown_fact": "The condition uses a piece of data the change does not have.",
  "errors.validation.cab.window_invalid":
    "The window is not valid: pick at least one day and a start time before the end time.",
  "errors.validation.cab.model_locked": "The model is already approved: reopen it as a draft to change it.",
  "errors.validation.cab.revocation_not_possible":
    "Only an approved model that is not already being revoked can have its revocation proposed.",
  "errors.validation.cab.outcome_not_allowed": "This item does not allow this outcome.",

  "errors.validation.transition_gate":
    "You cannot move to the next phase yet: something is missing. The items to complete are listed under the step button; fix them and try again.",

  "errors.validation.change.number_taken": "The number {number} already belongs to another change.",
  "errors.validation.change.application":
    "Pick applications from the catalog: an element of another type cannot be linked.",
  "errors.validation.change.window": "Invalid date and time: use the format 2026-12-12T22:00:00+01:00.",
  "errors.validation.change.plan_closed":
    'The window and the plan can be written while the change is "Registrato", that is before asking for authorization.',
  "errors.validation.change.window_order": "The end of the window must come after the start.",
  "errors.validation.change.verifications_closed": "Checks are recorded while the change is under observation.",
  "errors.validation.change.verification_outcome": "Outcome not allowed: to do, ok, ko or not applicable.",
  "errors.validation.change.verification_remove": "Only an item that has not been decided yet can be removed.",
  "errors.validation.change.links_closed": "Applications can be changed until the change is closed.",

  "errors.validation.devsecops.fix_matrix":
    "Fill in the whole table: green, yellow or red for every path and severity.",
  "errors.validation.devsecops.fix_too_many": "At most {max} libraries per fix attempt.",
  "errors.validation.devsecops.fix_strategy":
    "Library {item}: invalid path (lockfile, direct, parent, major, override, base_image, os_packages, remove).",
  "errors.validation.devsecops.fix_not_pending": "This fix is not waiting for a sign-off.",
  "errors.validation.devsecops.fix_cannot_decide": "You cannot sign off this fix.",
  "errors.validation.devsecops.fix_red_security": "A red fix is signed off by security.",
  "errors.validation.devsecops.fix_same_person": "You have already signed: another person's sign-off is needed.",
  "errors.validation.devsecops.fix_not_withdrawable": "The fix is already closed: it cannot be withdrawn.",

  "errors.validation.devsecops.blackout_dates":
    "A freeze has invalid dates: use YYYY-MM-DD and a start date not after the end date.",
  "errors.validation.devsecops.blackout_envs": "At most 20 environments per freeze.",

  "errors.validation.docplan.format": "The file is not a Regia document plan.",
  "errors.validation.docplan.too_many": "Too many documents in the plan.",
  "errors.validation.docplan.space": "The documents space does not exist.",
  "errors.validation.docplan.condition": 'The condition is not valid: write "field: value".',
  "errors.validation.projects.template_when": "A phase condition is not valid.",
  "errors.validation.docplan.role": "The role is not among the project roles.",
  "errors.validation.docplan.group": "The group does not exist.",
  "errors.validation.docplan.template": "The page template does not exist.",
  "errors.validation.docplan.key_format":
    "The key uses lowercase letters, digits and underscores, starting with a letter.",
  "errors.validation.docplan.complete_controlled": "The document has an approver: approval closes it, not the author.",
  "errors.validation.docplan.complete_status": "The document cannot be marked complete in this state.",
  "errors.validation.docplan.complete_no_version": "Save at least one version of the page before marking it complete.",
  "errors.validation.docplan.author_no_review":
    "The document has no approvers: it does not go to review, mark it complete instead.",
  "errors.validation.docplan.author_not_draft": "The document is sent to review from the draft.",
  "errors.validation.docplan.author_blocked": "It cannot be sent to review yet: {reasons}.",
  "errors.validation.docplan.author_no_version":
    "Write and save at least one version of the text before sending it to review.",
  "errors.validation.projects.gate_docs_missing":
    'Phase "{phase}" still has {count} documents to complete: {documents}.',
  "errors.validation.projects.template_key":
    "The template key uses lowercase letters, digits and underscores, starting with a letter.",
  "errors.validation.projects.template_system": "System templates cannot be changed.",
  "errors.validation.projects.deliverable_internal": "This is an internal plan document: follow it from its page.",
  "errors.validation.docplan.remind_status": "Only a document still to be written or completed can be reminded.",
  "errors.validation.docplan.remind_no_author":
    "The document has no author to remind: name one among the project people.",

  "errors.validation.devsecops.plan_in_asset":
    "This release is part of an asset release: edit it from the asset's “Edit the release”.",
  "errors.validation.devsecops.release_manual_future":
    "The date is in the future: a release is recorded once it is out.",
  "errors.validation.devsecops.manual_needs_application":
    "The planned release does not say which application goes out: recording it by hand needs the application.",
  "errors.validation.devsecops.manual_service_required":
    "The application has several services ({services}): choose which one went out.",
  "errors.validation.devsecops.manual_gate_failed": "The release gate blocks {version} in {environment}: {reasons}",
  "errors.validation.devsecops.release_voided": "The registration of this release was cancelled.",
  "errors.validation.devsecops.release_not_manual":
    "Only a release registered by hand can be cancelled: this one came from a pipeline.",

  "errors.validation.devsecops.import_nothing":
    "There are no Checkmarx results in the sheets: at least the project, severity and problem columns are needed.",
  "errors.validation.devsecops.import_too_many": "Too many projects at once: {max} at most.",
  "errors.validation.devsecops.import_project": "Project {project} is not in the sheets.",
  "errors.validation.devsecops.import_same_part":
    "Two rows go to part {service}: the second would erase the first. Pick one or change the name.",
  "errors.validation.devsecops.import_other_app":
    "Part {service} already belongs to another application: use another name.",
  "errors.validation.devsecops.import_cannot_create":
    "Part {service} belongs to no application: whoever configures DevSecOps can link it.",
  "errors.devsecops.import_too_large": "The sheets exceed 40 MB: import them in several rounds.",
  "errors.devsecops.import_files": "Pick one to ten Excel sheets.",
  "errors.validation.devsecops.import_unreadable": "{file} is not an Excel sheet (.xlsx) I can read.",
  "errors.validation.devsecops.manual_future": "The date of the finding cannot be in the future.",
  "errors.validation.devsecops.manual_duplicate": "This application already has a finding with this identifier.",
  "errors.validation.devsecops.manual_no_fix":
    "A finding added by hand has no service: the fix cannot be prepared from here.",
  "errors.validation.devsecops.manual_only":
    "Only findings written by hand or coming from a test can be corrected: the scanner's next report rewrites the others.",
  "errors.validation.devsecops.manual_closed": "The finding is closed: reopen it to correct it.",

  "errors.validation.sectest.already_booked": "There is already a test of this kind in progress for the application.",
  "errors.validation.sectest.applications_required": "Pick at least one application to test.",
  "errors.validation.sectest.cadence":
    "The cadence is not valid: months go from 1 to 120 and the criticality must exist.",
  "errors.validation.sectest.checklist_open": "Preparation is not finished: some checklist items are still open.",
  "errors.validation.sectest.concluded_locked": "The test is concluded: only the link to the report can be changed.",
  "errors.validation.sectest.external_ref_duplicate": "Another test already uses this provider reference.",
  "errors.validation.sectest.finding_app": "The finding's application is not part of the test.",
  "errors.validation.sectest.kind": "The test kind is penetration test, DAST, code review or audit.",
  "errors.validation.sectest.kind_locked": "The kind can only be changed while the test is requested.",
  "errors.validation.sectest.locked": "The test is cancelled: it can no longer be edited.",
  "errors.validation.sectest.not_concluded":
    "The test is not concluded: verification starts from the outcome of a concluded test.",
  "errors.validation.sectest.outcome": "The outcome is passed, passed with findings or failed.",
  "errors.validation.sectest.outcome_failed": "The test did not pass: it closes no requirement.",
  "errors.validation.sectest.outcome_required": "To conclude, give the outcome of the test.",
  "errors.validation.sectest.version_app": "The version does not belong to the application.",
  "errors.validation.sectest.window": "The execution window is not valid: the end cannot come before the start.",

  "errors.validation.testing.copy_plan": "Select a different cycle without additional cases or variants.",
  "errors.validation.testing.signed_scope":
    "This scope is already pending acceptance or signed. Create a new cycle for a different delivery.",
  "errors.validation.testing.variant":
    "Enter one combination per line, such as role=customer, channel=app. Use distinct names and at most 100 lines of 240 characters.",
  "errors.validation.testing.cycle_kind":
    "The cycle type is not one of: system, integration, acceptance, regression, performance, security.",
  "errors.validation.testing.project_type": "The element is not a project.",
  "errors.validation.testing.exit_criteria":
    "The exit criteria are not valid: numbers go from 0 to 100000 and the percentage from 0 to 100.",
  "errors.validation.testing.exit_not_met": "Acceptance cannot be requested: {lines}",
  "errors.validation.testing.acceptance_locked":
    "Acceptance has already been requested or signed: the type and project of the cycle cannot change.",
  "errors.validation.testing.acceptance_context":
    "To ask for the signature, say what is being delivered: the project, the change, or the application with its version.",
  "errors.validation.testing.acceptance_signer":
    "Nobody can sign yet: the application “{application}” has no “{role}”. Whoever manages it sets it under “People and roles”.",
  "errors.validation.testing.acceptance_signer_nowhere":
    "Nobody can sign yet: there is no “{role}”. Set the application of the cycle, or ask whoever runs the change to link it to its request.",
  "errors.validation.testing.acceptance_self":
    "You are the only person who can sign, and whoever asks cannot sign: have another test manager ask for the signature.",
  "errors.validation.testing.acceptance_results":
    "The imported cycle has no results yet: add them by running the import again from the source tool.",
  "errors.validation.testing.import_accepted":
    "The migration cannot be undone: the business signature has already been requested for some of its cycles ({count}).",
  "errors.validation.testing.acceptance_kind": "Acceptance is requested only for cycles of type acceptance.",
  "errors.validation.testing.acceptance_signed": "The cycle is already signed.",
  "errors.validation.testing.acceptance_empty": "The cycle has no planned case.",
  "errors.validation.testing.acceptance_off": "Approvals are not active in this organization.",
  "errors.validation.testing.acceptance_no_approvers":
    "Nobody can sign yet: “Who approves” names no one for test acceptance. Whoever administers the organization can fix it.",

  "errors.validation.testing.ai_nothing": "Choose at least one proposal to create or discard.",
  "errors.validation.testing.regression_application": "Set the cycle's application: it tells what has changed.",
  "errors.validation.testing.ai_title": "The case title is empty.",
  "errors.validation.testing.not_ready": "Test management is not set up in this organization yet.",
  "errors.validation.testing.space_kind": "Test cases live in work spaces.",
  "errors.validation.testing.folder_name": "A folder name cannot contain «/».",
  "errors.validation.testing.folder_exists": "There is already a folder with this name here.",
  "errors.validation.testing.folder_parent": "Invalid folder: it must be in the same space and not inside itself.",
  "errors.validation.testing.folder_depth": "Too many folder levels.",
  "errors.validation.testing.folder_not_empty": "The folder contains cases or subfolders: move them first.",
  "errors.validation.testing.step_action": "Every step needs an action.",
  "errors.validation.testing.too_many_steps": "At most 200 steps.",
  "errors.validation.testing.kind": "Invalid case kind.",
  "errors.validation.testing.application": "The application does not exist.",
  "errors.validation.testing.automation_exists": "There is already a case with this identifier for the application.",
  "errors.validation.testing.version_conflict": "Someone changed the steps in the meantime: reload and try again.",
  "errors.validation.testing.imported":
    "The cycle is imported: name, dates and results stay those of the source tool. Here you only set its type and what is being delivered.",
  "errors.validation.testing.cover_target":
    "A case verifies a story, an epic, a bug or a requirement, not another case.",
  "errors.validation.testing.cycle_status": "Invalid cycle status.",
  "errors.validation.testing.case_obsolete": "An obsolete case cannot be planned.",
  "errors.validation.testing.member": "The person does not exist.",
  "errors.validation.testing.too_many_items": "At most 2000 cases per cycle.",
  "errors.validation.testing.item_has_runs":
    "The case already has runs in the cycle: mark it not applicable instead of removing it.",
  "errors.validation.testing.cycle_closed": "The cycle is closed: reopen it to run tests.",
  "errors.validation.testing.case_missing": "The test case no longer exists.",
  "errors.validation.testing.run_done": "The run is finished: start a new one.",
  "errors.validation.testing.step_status": "Invalid step result.",
  "errors.validation.testing.run_status": "Invalid result: with a step not passed the run is not passed.",
  "errors.validation.testing.run_has_bugs": "Bugs were opened from this run: finish it instead of cancelling it.",
  "errors.validation.testing.step_has_bug": "The step already has its bug.",
  "errors.validation.testing.bug_space": "You cannot open bugs in this space.",
  "errors.validation.testing.source": "Invalid test tool.",
  "errors.validation.testing.junit": "The file is not a readable JUnit XML.",
  "errors.validation.testing.junit_empty": "The file contains no tests.",
  "errors.validation.testing.junit_too_many": "At most 5000 tests per file: split the file.",
  "errors.validation.testing.junit_space": "There is no work space for automated cases: specify one.",
  "errors.validation.testing.alm_unavailable": "The ALM connector is not available in this instance.",
  "errors.validation.testing.alm_project": "The project is not one of the ALM integration's projects.",
  "errors.validation.testing.alm_session": "Could not sign in to ALM: test the connection in the connector.",
  "errors.validation.testing.alm_busy": "A migration of this project is already running.",
  "errors.validation.testing.alm_not_running": "The migration is not running.",
} satisfies Translation<typeof it>;

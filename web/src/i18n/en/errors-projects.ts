// Traduzione inglese di it/errors-projects.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/errors-projects";

export default {
  "errors.validation.calendar.nothing_to_create":
    "There is no meeting to create: the dates fall on holidays or the body already has a meeting at that time.",
  "errors.validation.calendar.past": "The date has already passed: choose a future day.",
  "errors.validation.calendar.seats_booked": "There cannot be fewer places than the bookings already made.",
  "errors.validation.calendar.series_too_long": "A series has at most 60 meetings: choose a closer date.",
  "errors.validation.calendar.taken": "The body already has a meeting at that time: choose another day or time.",
  "errors.validation.calendar.until_before_start": "The series must end after the first meeting.",
  "errors.validation.agenda.not_bookable": "This body has no bookable agenda: switch it on in the body's settings.",
  "errors.validation.agenda.not_a_window": "This meeting is not a bookable window.",
  "errors.validation.agenda.window_closed": "The window is {status}: it can no longer be booked.",
  "errors.validation.agenda.window_past": "The window is already in the past: pick a future date.",
  "errors.validation.agenda.window_exists":
    "There is already a window at that date and time: pick another day or time.",
  "errors.validation.agenda.window_full": "The window is full: it holds {capacity} items.",
  "errors.validation.agenda.element_type":
    'An item of type "{type}" cannot be booked: use a project, a request or a work package.',
  "errors.validation.agenda.already_booked":
    "{key} is already booked: cancel the existing booking before picking another.",
  "errors.validation.agenda.attachment_invalid": "One of the chosen attachments does not belong to the item.",
  "errors.validation.agenda.booking_locked":
    "The booking can no longer be cancelled: the meeting has already taken place.",
  "errors.validation.agenda.promise_before": "The promised date cannot be before the meeting.",
  "errors.validation.agenda.promise_after": "The outcome is promised and delivered once the meeting has been held.",
  "errors.validation.agenda.already_delivered": "The outcome has already been delivered.",
  "errors.validation.agenda.time_invalid": "The time is not valid: write it as hours and minutes, for example 10:00.",

  "errors.validation.board.type_lacks_phase":
    "An item of type {type} has no phase in the column “{column}”: assign the column a phase of its process or move it by hand.",
  "errors.validation.board.type_unknown": "Column “{name}”: the type {type} is not on the board.",
  "errors.validation.board.sort_invalid": "The board can be sorted manually or by due date.",
  "errors.validation.board.no_draft": "There is no draft to publish: edit the columns first.",
  "errors.validation.board.no_columns": "The board needs at least one column.",
  "errors.validation.board.page_needs_all":
    "Per-column pages only apply when the board shows the whole space, without a sprint.",
  "errors.validation.board.cursor": "The card to continue from is no longer in this column: reload the board.",

  "errors.validation.projects.part_over_unlocked":
    "With this share the parts reach {total}, but {unlocked} of the approved budget ({approved}) is released: this part can have at most {room}. To go further, ask whoever governs the budget to release another tranche.",
  "errors.validation.projects.additional_project_key": "The project creation key must be a UUID.",
  "errors.validation.projects.tranche_amount": "The amount of the tranche must be greater than zero.",
  "errors.validation.projects.tranche_note": "The note is too long (at most {max} characters).",
  "errors.validation.projects.tranche_off":
    "The organization does not use the budget in tranches: the approved budget is already all available.",
  "errors.validation.projects.tranche_no_budget":
    "The project has no approved budget yet: there is nothing to release.",
  "errors.validation.projects.tranche_over_approved":
    "Tranches cannot exceed the approved budget ({approved}): {unlocked} already released, {room} still to release.",
  "errors.validation.projects.tranche_calendar":
    "Project money is released in instalments: release the next one in “Project money”.",
  "errors.validation.projects.tranche_closed": "The project is closed or cancelled: no more tranches can be released.",

  "errors.validation.finance.mapping_hours_or_minutes": "Map just one column to hours or minutes, not both.",
  "errors.validation.finance.import_target": "That import target isn't allowed. Choose costs or hours.",

  "errors.validation.work.label_exists": "A label named «{name}» already exists.",
  "errors.validation.work.move_same_space": "It is already in space {space}.",
  "errors.validation.work.move_not_team_space": "The destination is not a team space.",
  "errors.validation.work.move_type_not_admitted": "The {space} team does not work with these types: {types}.",
  "errors.validation.work.change_type_parent":
    "As a {type} it cannot sit under {parent}: detach it first or pick another type.",
  "errors.validation.work.change_type_children":
    "As a {type} it cannot have the children it has: move or delete them first.",
  "errors.validation.work.change_type_key": "A {type} has a different key: the type cannot be changed from here.",
  "errors.validation.work.change_type_same": "It is already of type {type}.",
  "errors.validation.work.no_matching_phase":
    "The destination process has no phase like «{phase}»: move it to another phase first.",
  "errors.validation.assignee_cannot_read":
    "Access is restricted and this person is not among those who can see it. Add them to the list, then assign the work.",
  "errors.validation.watcher_cannot_read": "This person cannot read the item: they would not see it.",
  "errors.validation.testing.run_imported": "The run was imported: bugs stay where they are.",
  "errors.validation.testing.not_a_bug": "This item is not a bug.",
  "errors.validation.testing.step_no_bug": "The step has no linked bug.",

  "errors.validation.work.item_type_invalid": "Type not allowed: choose one of {types}.",
  "errors.validation.type.archive_in_use": "The type has {count} items: it can only be archived when it has none.",

  "errors.validation.projects.revoke_reason": "Explain why the acceptance must be revoked.",
  "errors.validation.projects.revoke_status":
    "Only an acceptance can be revoked: the progress claim or deliverable isn't accepted.",
  "errors.validation.projects.contact_email": "Invalid email address.",
  "errors.validation.projects.contact_suspended": "This person is suspended: ask an administrator to reactivate them.",

  "errors.validation.projects.dep_kind":
    "Dependency type not allowed: finish-to-start, start-to-start, or finish-to-finish.",
  "errors.validation.projects.dep_lag": "The lag goes from 0 to 365 working days.",
  "errors.validation.projects.dep_self": "An item cannot depend on itself.",
  "errors.validation.projects.dep_unknown": "“{ref}” is not an item of this project.",
  "errors.validation.projects.gate_closed": "The phase “{phase}” has a gate to approve before moving on.",
  "errors.validation.projects.gate_work_open":
    "The gate of phase “{phase}” opens once the work of the phase is done: some work is still open.",
  "errors.validation.projects.gate_automatic_waiver":
    "This gate asks for no signatures, so nobody can sign a waiver. If it is not needed, an administrator can switch it off.",
  "errors.validation.projects.gate_no_policy": "No rule says who approves phase gates: set one up in “Who approves”.",
  "errors.validation.projects.gate_off": "The phase has no approval gate.",
  "errors.validation.projects.gate_status": "The gate is already awaiting approval or approved.",
  "errors.validation.projects.mode": "Delivery mode not allowed: agile, waterfall, or supplier.",
  "errors.validation.projects.no_approvals": "The approval engine is not available.",
  "errors.validation.projects.percent": "The percentage goes from 0 to 100.",
  "errors.validation.projects.progress_milestone": "A milestone does not progress: mark it as reached.",
  "errors.validation.projects.confidential_target":
    "The project does not inherit this request’s confidentiality. Review access before transferring its content.",
  "errors.validation.projects.request_not_approved":
    "The request is not approved yet: it becomes a project after approval.",
  "errors.validation.projects.template": "Project template not allowed: agile, waterfall, mixed, or contract.",
  "errors.validation.projects.weight": "The weight must be greater than zero.",
  "errors.validation.projects.part_amount": "The amount cannot be negative.",
  "errors.validation.projects.part_over_budget":
    "The shares assigned to the parts exceed the approved budget of the project. Reduce this share or another one, or ask for a new version of the budget.",
  "errors.validation.projects.xdep_same": "The milestone belongs to this project: use the plan dependencies.",
  "errors.validation.projects.xdep_item": "The item does not belong to this project.",
  "errors.validation.projects.xdep_need": "Give the date it is needed by or the dependent item.",
  "errors.validation.projects.xdep_exists": "This dependency already exists.",
  "errors.validation.projects.contract_supplier": "The contract belongs to another supplier.",
  "errors.validation.projects.tolerance_days": "The tolerance goes from 0 to 365 working days.",
  "errors.validation.projects.tolerance_budget": "The budget tolerance goes from 0 to 100%.",
  "errors.validation.projects.baseline_exists":
    "{key} dates and estimates are fixed by baseline {number}: changing them takes a change request, which once approved becomes the next baseline.",
  "errors.validation.projects.baseline_empty": "The plan is empty: add at least one item before setting the baseline.",
  "errors.validation.projects.baseline_missing": "The plan has no baseline yet: set it before requesting a change.",
  "errors.validation.projects.cr_no_policy": "No rule says who approves change requests: set one up in “Who approves”.",
  "errors.validation.projects.cr_open": "The project already has an open change request.",
  "errors.validation.projects.claim_empty": "Enter the percentage reached or the amount of the progress claim.",
  "errors.validation.projects.claim_pending":
    "A progress claim is already awaiting a decision: wait for the project manager.",
  "errors.validation.projects.claim_backwards":
    "The percentage is cumulative and can't go below the last accepted progress claim ({percent}%).",
  "errors.validation.projects.claim_status":
    "Only a submitted progress claim still awaiting a decision can be decided.",
  "errors.validation.projects.deliverable_status": "The deliverable isn't in the right state for this action.",
  "errors.validation.projects.not_supplier": "Progress claims apply only to work packages assigned to a supplier.",
  "errors.validation.projects.not_work_package": "Progress claims and deliverables belong to a work package.",
  "errors.validation.projects.reason_required": "Write the reason: the supplier will read it.",
  "errors.validation.projects.cr_status": "The change request is no longer waiting to be sent.",
  "errors.validation.projects.cr_withdraw":
    "Only a change request waiting to be sent or awaiting approval can be withdrawn.",
  "errors.validation.projects.manager_type": "Only projects and programmes have a manager to change.",
  "errors.validation.projects.sheet_type": "The project sheet is written on a project.",
  "errors.validation.projects.manager_required": "The manager is required: choose a person.",
  "errors.validation.work.epic_agile_only": "Only agile work packages get an epic.",
  "errors.validation.work.wp_no_team": "The work package has no responsible team.",

  "errors.validation.work.timesheet_no_defer": "A timesheet is approved or rejected: it can't be deferred.",

  "errors.validation.wait_not_late": "This is not late: a reminder can be sent only after the limit.",
  "errors.validation.wait_nobody": "Nobody can receive the reminder: assign a person or a group first.",
  "errors.validation.reviews.scope_mismatch":
    "The type “{name}” does not open here: check its scope (request and impact, or project and work package).",
  "errors.validation.reviews.wp_not_of_project": "The work package is not part of this project.",
} satisfies Translation<typeof it>;

// Committee messages: specific body, decision corrections (usability review, G9 and G11).
import type { Translation } from "../types";
import type it from "../it/errors-comitati";

export default {
  "errors.validation.governance.merge_same": "Choose another board to merge this one into.",
  "errors.validation.governance.merge_archived": "One of the two boards is archived: only active boards can be merged.",
  "errors.validation.governance.merge_kind": "Only boards of the same type can be merged.",
  "errors.validation.approval.body_gone": "The body that should decide is archived or no longer exists: change who approves in “Who approves”.",
  "errors.validation.chi_approva.body_gone": "Threshold {rule}, step {step}: the chosen body is archived or no longer exists. Choose another one.",
  "errors.validation.chi_approva.body_ambiguous": "Threshold {rule}, step {step}: there are {count} “{body}” bodies. Choose which one decides.",
  "errors.validation.approval.reopen_not_decided": "This step has not been decided: there is nothing to correct.",
  "errors.validation.approval.reopen_later_decided": "Another decision was taken after this one: the request has moved on and cannot be corrected from here.",
  "errors.validation.approval.reopen_applied": "The outcome of this approval has already been applied (budget or transfer): it cannot be corrected from here.",
  "errors.validation.approval.reopen_moved_on": "The request has already moved on (it is now in “{phase}”): to take it back use “Correct the stage”.",
  "errors.validation.approval.reopen_closed": "The approval request was withdrawn or cancelled: there is nothing to correct.",
  "errors.validation.governance.correct_status": "The meeting is {status}: there are no decisions to correct.",
  "errors.validation.governance.correct_undecided": "{key} has not been decided yet: record the decision.",
  "errors.validation.governance.correct_same": "The decision is the same: change the outcome, the note or the conditions.",
} satisfies Translation<typeof it>;

// Errors for withdrawing and reminding approvals, demand data and “Who approves” (usability review, first wave).
import type { Translation } from "../types";
import type it from "../it/errors-ondata1b";

export default {
  "errors.validation.approval.role_missing": "{type} {key} has no “{role}”: assign it in People and roles before asking for approval.",
  "errors.validation.approval.withdraw_subject": "This approval can't be withdrawn here: use the command on its own page.",
  "errors.validation.approval.reminded_recently": "A reminder for this decision was sent in the last few hours: try again tomorrow.",
  "errors.validation.demand.reason_mandatory": "Write why the regulatory obligation changes: it moves the request in the ranking and stays in the history.",
  "errors.validation.demand.reason_after_approval": "The request is already approved: write why the estimate changes.",
  "errors.validation.chi_approva.due_days": "The deadline goes from 0 (none) to {max} business days.",
} satisfies Translation<typeof it>;

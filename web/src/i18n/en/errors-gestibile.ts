// Errors of the commands to change what is shown (manageable compliance, C13-C21).
import type { Translation } from "../types";
import type it from "../it/errors-gestibile";

export default {
  "errors.validation.devsecops.campaign_closed_edit": "A closed campaign cannot be edited: open a new one.",
  "errors.validation.risk.fix_reason": "Explain why you are correcting: it stays in the history.",
  "errors.validation.risk.fix_not_sent": "Only a recorded submission can be corrected.",
  "errors.validation.risk.fix_nothing": "Nothing changed: edit the date, reference or channel.",
  "errors.validation.risk.reopen_not_waived": "You can only go back from a notice declared not due.",
  "errors.validation.problems.not_work": "Link team work: a task, story, bug or epic.",
  "errors.validation.problems.already_linked": "This work is already linked to the problem.",
  "errors.validation.problems.unlink_not_work": "Only the link to a piece of work can be removed.",
  "errors.validation.grc.evidence_auto_locked": "Automatic evidence cannot be edited: whoever sends it sends it again.",
  "errors.validation.grc.evidence_signed_locked": "The evidence is already approved and signed: revoke it and upload the right one.",
  "errors.validation.grc.evidence_closed_locked": "Rejected or revoked evidence cannot be edited: upload new evidence.",
  "errors.validation.grc.evidence_nothing": "Nothing changed.",
  "errors.validation.audit.control_has_work": { one: "{count} control already has samples, reviews, requests or findings: it cannot be removed from the engagement.", other: "{count} controls already have samples, reviews, requests or findings: they cannot be removed from the engagement." },
  "errors.validation.audit.nothing_changed": "Nothing changed.",
} satisfies Translation<typeof it>;

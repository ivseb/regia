// Administrator actions on someone else's behalf (internal/engine/by_admin.go, web/src/ufficio.ts).
import type { Translation } from "../types";
import type it from "../it/ufficio";

export default {
  "ufficio.dialog.title": "Act as administrator",
  "ufficio.dialog.inPlaceOf":
    "You are acting as administrator in place of whoever has to do it — {who}. Write why: it stays in the history and whoever had to act gets a notice.",
  "ufficio.dialog.generic":
    "You are acting as administrator in place of whoever has to do it. Write why: it stays in the history.",
  "ufficio.dialog.reason": "Why you act as administrator",
  "ufficio.dialog.go": "Confirm as administrator",
  "ufficio.dialog.cancel": "Cancel",

  "ufficio.passaggio.line": "You do it as administrator: the checks are not met.",
  "ufficio.passaggio.warning":
    "You are acting as administrator: “{label}” goes past the checks that are not met, listed above. The reason stays in the history and reaches whoever had to act, if the check belongs to someone.",
  "ufficio.passaggio.reason": "Why you do “{label}” as administrator (it stays in the history)",
  "ufficio.passaggio.go": "Confirm “{label}” as administrator",

  "ufficio.review.banner":
    "You are acting as administrator in place of whoever has to do it — {who}. Whoever had to act gets a notice.",
  "ufficio.review.whoCompile": "Filled in by {who}.",
  "ufficio.review.whoExam": "Examined by {who}.",
  "ufficio.review.decide":
    "You decide as administrator in place of the examining team — {who}. The reason is required: it stays in the history and the team reads it.",
  "ufficio.review.decideReason": "Write the reason: you decide as administrator.",

  "ufficio.history.line": "{action} as administrator, in place of whoever had to do it — {who}",
  "ufficio.history.lineNoWho": "{action} as administrator",
  "ufficio.history.reason": "{line}: “{reason}”",
  "ufficio.history.state":
    "moved as administrator from {from} to {to}, past the checks that were not met ({gates}): “{comment}”",
  "ufficio.azione.generic": "acted",
  "ufficio.azione.review.answer": "filled in the questionnaire",
  "ufficio.azione.review.decide": "decided the outcome",
  "ufficio.azione.review.prescription": "changed the prescriptions",
  "ufficio.azione.review.assign": "assigned a section",
  "ufficio.azione.element.edit_locked": "changed the closed or in-approval item",
  "ufficio.azione.field.locked": "changed a locked field",
  "ufficio.azione.projects.rebaseline": "created a new baseline without a change request",
  "ufficio.azione.requirement.verify": "verified the requirement",
  "ufficio.azione.exception.edit": "changed the exception",
  "ufficio.azione.devsecops.fix_decision": "decided the fix",
  "ufficio.azione.meeting.decide": "recorded the meeting decision",
  "ufficio.azione.meeting.approve_minutes": "approved the minutes",
  "ufficio.azione.meeting.correct": "corrected the meeting decision",
  "ufficio.azione.evidence.validate_own": "validated their own evidence",
  "ufficio.azione.timesheet.decide_own": "decided their own timesheet",
  "ufficio.azione.status_report.acknowledge_own": "acknowledged their own status report",
  "ufficio.azione.portfolio.score": "scored the request",
  "ufficio.azione.comment.edit": "edited someone else's comment",
  "ufficio.azione.access.self_review": "reviewed their own access",
  "ufficio.azione.config.proposal.withdraw": "withdrew someone else's proposal",

  "ufficio.campo.note":
    "Locked in this stage (editable until “{until}”): you change it as administrator, and it stays in the history.",
  "ufficio.campo.notes":
    "Locked in this stage: {names}. You change them as administrator, and it stays in the history.",

  "ufficio.notif.label": "Administrator actions on your behalf",
  "ufficio.notif.hint": "When the organization administrator acts in place of you or your team.",
  "ufficio.notif.plain": "{actor} acted as administrator on {key}, in place of whoever had to do it — {who}",
  "ufficio.notif.withReason":
    "{actor} acted as administrator on {key}, in place of whoever had to do it — {who}: “{reason}”",
  "ufficio.notif.review_answer":
    "{actor} filled in, as administrator, the questionnaire of {key}, in place of whoever had to do it — {who}",
  "ufficio.notif.review_decide":
    "{actor} decided, as administrator, the outcome of {key}, in place of whoever had to do it — {who}: “{reason}”",
  "ufficio.notif.review_prescription":
    "{actor} changed, as administrator, the prescriptions of {key}, in place of whoever had to do it — {who}",
  "ufficio.notif.review_assign":
    "{actor} assigned, as administrator, a section of {key}, in place of whoever had to do it — {who}",
  "ufficio.notif.gate_override": "{actor} moved, as administrator, {key} past the checks that were not met: “{reason}”",
  "ufficio.notif.field_locked": "{actor} changed, as administrator, a locked field of {key}",
} satisfies Translation<typeof it>;

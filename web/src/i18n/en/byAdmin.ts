// Traduzione inglese di it/byAdmin.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/byAdmin";

export default {
  "byAdmin.dialog.title": "Act as administrator",
  "byAdmin.dialog.inPlaceOf":
    "You are acting as administrator in place of whoever has to do it — {who}. Write why: it stays in the history and whoever had to act gets a notice.",
  "byAdmin.dialog.generic":
    "You are acting as administrator in place of whoever has to do it. Write why: it stays in the history.",
  "byAdmin.dialog.discoveryChange":
    "This Discovery belongs to {who} and you do not take part in it. To change it, say why: I ask only once and it stays in the log. Reading it needs nothing.",
  "byAdmin.dialog.reason": "Why you act as administrator",
  "byAdmin.dialog.go": "Confirm as administrator",
  "byAdmin.dialog.cancel": "Cancel",

  "byAdmin.passaggio.line": "You do it as administrator: the checks are not met.",
  "byAdmin.passaggio.warning":
    "You are acting as administrator: “{label}” goes past the checks that are not met, listed above. The reason stays in the history and reaches whoever had to act, if the check belongs to someone.",
  "byAdmin.passaggio.reason": "Why you do “{label}” as administrator (it stays in the history)",
  "byAdmin.passaggio.go": "Confirm “{label}” as administrator",

  "byAdmin.review.banner":
    "You are acting as administrator in place of whoever has to do it — {who}. Whoever had to act gets a notice.",
  "byAdmin.review.whoCompile": "Filled in by {who}.",
  "byAdmin.review.whoExam": "Examined by {who}.",
  "byAdmin.review.decide":
    "You decide as administrator in place of the examining team — {who}. The reason is required: it stays in the history and the team reads it.",
  "byAdmin.review.decideReason": "Write the reason: you decide as administrator.",

  "byAdmin.history.line": "{action} as administrator, in place of whoever had to do it — {who}",
  "byAdmin.history.lineNoWho": "{action} as administrator",
  "byAdmin.history.reason": "{line}: “{reason}”",
  "byAdmin.history.state":
    "moved as administrator from {from} to {to}, past the checks that were not met ({gates}): “{comment}”",
  "byAdmin.azione.confidential.read": "opened the confidential request",
  "byAdmin.azione.role.separation": "assigned incompatible roles",
  "byAdmin.azione.generic": "acted",
  "byAdmin.azione.review.answer": "filled in the questionnaire",
  "byAdmin.azione.review.decide": "decided the outcome",
  "byAdmin.azione.review.prescription": "changed the prescriptions",
  "byAdmin.azione.review.assign": "assigned a section",
  "byAdmin.azione.element.edit_locked": "changed the closed or in-approval item",
  "byAdmin.azione.field.locked": "changed a locked field",
  "byAdmin.azione.projects.rebaseline": "created a new baseline without a change request",
  "byAdmin.azione.requirement.verify": "verified the requirement",
  "byAdmin.azione.requirement.verify_bulk": "verified the requirements in bulk",
  "byAdmin.azione.exception.edit": "changed the exception",
  "byAdmin.azione.devsecops.fix_decision": "decided the fix",
  "byAdmin.azione.security.answer": "answered security",
  "byAdmin.azione.meeting.decide": "recorded the meeting decision",
  "byAdmin.azione.meeting.approve_minutes": "approved the minutes",
  "byAdmin.azione.meeting.correct": "corrected the meeting decision",
  "byAdmin.azione.evidence.validate_own": "validated their own evidence",
  "byAdmin.azione.timesheet.decide_own": "decided their own timesheet",
  "byAdmin.azione.status_report.acknowledge_own": "acknowledged their own status report",
  "byAdmin.azione.portfolio.score": "scored the request",
  "byAdmin.azione.comment.edit": "edited someone else's comment",
  "byAdmin.azione.access.self_review": "reviewed their own access",
  "byAdmin.azione.config.proposal.withdraw": "withdrew someone else's proposal",

  "byAdmin.campo.note":
    "Locked in this stage (editable until “{until}”): you change it as administrator, and it stays in the history.",
  "byAdmin.campo.notes":
    "Locked in this stage: {names}. You change them as administrator, and it stays in the history.",

  "byAdmin.notif.label": "Administrator actions on your behalf",
  "byAdmin.notif.hint": "When the organization administrator acts in place of you or your team.",
  "byAdmin.notif.plain": "{actor} acted as administrator on {key}, in place of whoever had to do it — {who}",
  "byAdmin.notif.withReason":
    "{actor} acted as administrator on {key}, in place of whoever had to do it — {who}: “{reason}”",
  "byAdmin.notif.review_answer":
    "{actor} filled in, as administrator, the questionnaire of {key}, in place of whoever had to do it — {who}",
  "byAdmin.notif.review_decide":
    "{actor} decided, as administrator, the outcome of {key}, in place of whoever had to do it — {who}: “{reason}”",
  "byAdmin.notif.review_prescription":
    "{actor} changed, as administrator, the prescriptions of {key}, in place of whoever had to do it — {who}",
  "byAdmin.notif.review_assign":
    "{actor} assigned, as administrator, a section of {key}, in place of whoever had to do it — {who}",
  "byAdmin.notif.gate_override": "{actor} moved, as administrator, {key} past the checks that were not met: “{reason}”",
  "byAdmin.notif.field_locked": "{actor} changed, as administrator, a locked field of {key}",
  "byAdmin.azione.security.closure": "confirmed their own declaration",
} satisfies Translation<typeof it>;

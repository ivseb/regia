// Audit log: labels of the committee actions (usability review, third wave: G11 and G12).
import type { Translation } from "../types";
import type it from "../it/configurazione-registro-comitati";

export default {
  "configurazione.audit.action.approval.reopen": "Approval decision reopened to correct it",
  "configurazione.audit.action.approval.condition.update": "Owner or due date of a condition changed",
  "configurazione.audit.action.approval.condition.met": "Approval condition met",
  "configurazione.audit.action.approval.condition.reopen": "Approval condition reopened",
  "configurazione.audit.action.governance.meeting.decision_correct": "Meeting decision corrected",
  "configurazione.audit.action.governance.minutes.rectify": "Decision rectified after the minutes",
} satisfies Translation<typeof it>;

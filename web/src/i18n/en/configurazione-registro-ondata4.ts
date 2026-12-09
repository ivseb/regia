// Audit log, wave 4: signed acceptance, waiver classes, renewals and remediation plans, ratification in session.
import type { Translation } from "../types";
import type it from "../it/configurazione-registro-ondata4";

export default {
  "configurazione.audit.action.testing.acceptance.request": "Acceptance signature requested",
  "configurazione.audit.action.testing.acceptance.signed": "Acceptance signed",
  "configurazione.audit.action.testing.acceptance.rejected": "Acceptance rejected",
  "configurazione.audit.action.testing.acceptance.withdrawn": "Acceptance request withdrawn",
  "configurazione.audit.action.testing.acceptance.decayed": "Acceptance lapsed after a new run",
  "configurazione.audit.action.waiver_class.create": "Waiver class created",
  "configurazione.audit.action.waiver_class.update": "Waiver class changed",
  "configurazione.audit.action.devsecops.vuln_exception_renewed": "Vulnerability exception renewed",
  "configurazione.audit.action.devsecops.vuln_plan_step": "Remediation plan step done",
  "configurazione.audit.action.governance.ratification.ratificata": "Off-session decision ratified",
  "configurazione.audit.action.governance.ratification.non_ratificata": "Off-session decision not ratified",
} satisfies Translation<typeof it>;

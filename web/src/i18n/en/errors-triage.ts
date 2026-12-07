// Vulnerability triage errors and audit log (VEX statements, internal/modules/devsecops/vulnvex.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.vex_cve": "Invalid identifier: enter the CVE (e.g. CVE-2024-3094) or the advisory (GHSA-…).",
  "errors.validation.devsecops.vex_until_past": "The statement's expiry must be in the future.",
  "errors.validation.devsecops.vex_too_long": "A statement lasts at most one year, then it is reviewed.",
  "errors.validation.devsecops.vex_application": "Choose an application from the catalogue.",
  "errors.validation.devsecops.vex_duplicate": "A statement is already in force for this CVE with the same package and application: withdraw it first.",
  "errors.validation.devsecops.vex_revoked": "The statement has already been withdrawn.",
  "errors.validation.devsecops.vex_security_only": "Only security can write a statement for all applications: choose an application of your team.",
  "errors.validation.devsecops.vex_not_lead": "You can only declare for the applications of the team you lead; for the others ask security.",
  "errors.validation.devsecops.join_self": "You cannot join an application with itself.",
  "errors.validation.devsecops.join_third_party": "Only third-party applications can be joined.",
  "errors.validation.devsecops.join_confidential": "The applications to join must have the same confidentiality.",
} satisfies Source;

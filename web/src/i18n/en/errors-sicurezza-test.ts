// Errors of the planned security tests and of bulk verification (internal/modules/sectest, requirements/verify_sectest.go).
import type { Translation } from "../types";
import type it from "../it/errors-sicurezza-test";

export default {
  "errors.validation.sectest.already_booked": "There is already a test of this kind in progress for the application.",
  "errors.validation.sectest.applications_required": "Pick at least one application to test.",
  "errors.validation.sectest.cadence": "The cadence is not valid: months go from 1 to 120 and the criticality must exist.",
  "errors.validation.sectest.checklist_open": "Preparation is not finished: some checklist items are still open.",
  "errors.validation.sectest.concluded_locked": "The test is concluded: only the link to the report can be changed.",
  "errors.validation.sectest.external_ref_duplicate": "Another test already uses this provider reference.",
  "errors.validation.sectest.finding_app": "The finding's application is not part of the test.",
  "errors.validation.sectest.kind": "The test kind is penetration test, DAST, code review or audit.",
  "errors.validation.sectest.kind_locked": "The kind can only be changed while the test is requested.",
  "errors.validation.sectest.locked": "The test is cancelled: it can no longer be edited.",
  "errors.validation.sectest.not_concluded": "The test is not concluded: verification starts from the outcome of a concluded test.",
  "errors.validation.sectest.outcome": "The outcome is passed, passed with findings or failed.",
  "errors.validation.sectest.outcome_failed": "The test did not pass: it closes no requirement.",
  "errors.validation.sectest.outcome_required": "To conclude, give the outcome of the test.",
  "errors.validation.sectest.version_app": "The version does not belong to the application.",
  "errors.validation.sectest.window": "The execution window is not valid: the end cannot come before the start.",
} satisfies Translation<typeof it>;

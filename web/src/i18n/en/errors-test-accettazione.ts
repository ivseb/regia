// Errors of the cycle type and project, the exit criteria and the acceptance (internal/modules/testmgmt).
import type { Source } from "../types";

export default {
  "errors.validation.testing.copy_plan": "Select a different cycle without additional cases or variants.",
  "errors.validation.testing.signed_scope": "This scope is already pending acceptance or signed. Create a new cycle for a different delivery.",
  "errors.validation.testing.variant": "Enter one combination per line, such as role=customer, channel=app. Use distinct names and at most 100 lines of 240 characters.",
  "errors.validation.testing.cycle_kind": "The cycle type is not one of: system, integration, acceptance, regression, performance, security.",
  "errors.validation.testing.project_type": "The element is not a project.",
  "errors.validation.testing.exit_criteria": "The exit criteria are not valid: numbers go from 0 to 100000 and the percentage from 0 to 100.",
  "errors.validation.testing.exit_not_met": "Acceptance cannot be requested: {lines}",
  "errors.validation.testing.acceptance_locked": "Acceptance has already been requested or signed: the type and project of the cycle cannot change.",
  "errors.validation.testing.acceptance_project": "To ask for acceptance the cycle must belong to a project.",
  "errors.validation.testing.acceptance_kind": "Acceptance is requested only for cycles of type acceptance.",
  "errors.validation.testing.acceptance_signed": "The cycle is already signed.",
  "errors.validation.testing.acceptance_empty": "The cycle has no planned case.",
  "errors.validation.testing.acceptance_off": "Approvals are not active in this organization.",
  "errors.validation.testing.acceptance_no_approvers": "The project has no business contact who can sign: set one among the project roles.",
} satisfies Source;

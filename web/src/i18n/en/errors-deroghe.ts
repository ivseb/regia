// Errors of waiver classes, renewals and remediation plans (internal/modules/deadlines, requirements/exception.go, devsecops/vulnplan.go).
import type { Translation } from "../types";
import type it from "../it/errors-deroghe";

export default {
  "errors.validation.waivers.condition_invalid": "The class condition is not valid: {error}",
  "errors.validation.waivers.max_renewals": "This class allows at most {max} renewals and {used} have been used: a new request is needed.",
  "errors.validation.waivers.renew_stage": "Only a waiver or exception in force, or recently expired, can be renewed.",
  "errors.validation.waivers.renew_window": "Renew in the last {notice} days of validity or up to {grace} days after expiry.",
  "errors.validation.waivers.renew_pending": "A renewal is already in progress.",
  "errors.validation.waivers.renew_no_findings": "All the vulnerabilities are already closed: there is nothing to renew.",
  "errors.validation.waivers.plan_severity": "A remediation plan is for high or critical vulnerabilities.",
  "errors.validation.waivers.plan_critical": "For critical vulnerabilities you need a waiver class that allows the remediation plan.",
  "errors.validation.waivers.plan_steps": "A remediation plan has 1 to 20 steps.",
  "errors.validation.waivers.steps_only_plan": "Steps only apply to a remediation plan.",
  "errors.validation.waivers.step_action": "Step {step}: say what will be done.",
  "errors.validation.waivers.step_due": "Step {step}: say by when.",
  "errors.validation.waivers.step_due_range": "Step {step}: the due date cannot be after the plan's target date ({until}).",
  "errors.validation.waivers.plan_not_active": "Steps are marked done when the plan is in force.",
} satisfies Translation<typeof it>;

import type { Translation } from "../types";
import type it from "../it/errors-chi-approva";

export default {
  "errors.validation.chi_approva.independent": "For independent review choose a project phase step requiring one signature from people, groups or roles.",
  "errors.approval.policy_changed": "Someone else changed who approves while you were working: reload the page and make your change again.",
  "errors.validation.chi_approva.rules_count": "Between 1 and {max} thresholds are needed.",
  "errors.validation.chi_approva.no_thresholds": "No thresholds here: a single list of steps always applies.",
  "errors.validation.chi_approva.threshold_kind": "Threshold {rule}: thresholds here are written on another value (the amount or the risk level).",
  "errors.validation.chi_approva.threshold_empty": "Threshold {rule}: no value triggers it.",
  "errors.validation.chi_approva.no_steps": "Threshold {rule}: at least one approval step is needed.",
  "errors.validation.chi_approva.too_many_steps": "Threshold {rule}: at most {max} steps.",
  "errors.validation.chi_approva.step_empty": "Threshold {rule}, step {step}: choose 1 to {max} people, roles or bodies.",
  "errors.validation.chi_approva.approver_choice": "Threshold {rule}, step {step}: each approver is a person, a role or a body.",
  "errors.validation.chi_approva.role_unknown": "Threshold {rule}, step {step}: the role “{role}” no longer exists.",
  "errors.validation.chi_approva.body_unknown": "Threshold {rule}, step {step}: no active body “{body}”.",
  "errors.validation.chi_approva.member_unknown": "Threshold {rule}, step {step}: the chosen person is missing or not active.",
  "errors.validation.chi_approva.threshold_order": "Threshold {rule} never applies: the ones before already cover its values. Put them in increasing order.",
  "errors.validation.chi_approva.uncovered": "Some values have no threshold: the last one must cover everything else (“Above”).",
  "errors.validation.chi_approva.outcome_phase": "The stage “{phase}” does not exist in the process.",
  "errors.validation.chi_approva.stage_not_creatable": "This approval flow cannot be created here ({stage}).",
} satisfies Translation<typeof it>;

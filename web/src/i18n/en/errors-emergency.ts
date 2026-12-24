// Traduzione inglese di it/errors-emergency.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/errors-emergency";

export default {
  "errors.validation.emergency.disabled": "Emergency access is not enabled in this organization.",
  "errors.validation.emergency.reason": "Write the reason (at most 1000 characters).",
  "errors.validation.emergency.hours": "Choose from 1 to {max} hours.",
  "errors.validation.emergency.target": "Give an existing unit or object.",
  "errors.validation.emergency.role": "This role does not give emergency access, or you do not have it.",
  "errors.validation.emergency.role_scope": "The role cannot be given on this kind of target.",
  "errors.validation.emergency.role_admin":
    "A role with administration or configuration permissions cannot give emergency access.",
  "errors.validation.emergency.already_active": "You already have an active emergency access here.",
  "errors.validation.emergency.outcome": "Choose the outcome: justified or not justified.",
  "errors.validation.emergency.note": "Write the review note (at most 2000 characters).",
  "errors.validation.emergency.reviewed": "The review is already closed.",
  "errors.validation.emergency.scope": "Invalid list.",
  "errors.validation.role.organization_scope": "Choose a role that can be assigned across the organization.",
  "errors.validation.role.expiry_required": "This role can only be given with an expiry date.",
  "errors.validation.role.expiry_too_long": "The expiry date is beyond this role's limit.",
  "errors.perimeter.read_only": "Your access is read-only.",
} satisfies Translation<typeof it>;

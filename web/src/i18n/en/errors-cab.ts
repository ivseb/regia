import type { Translation } from "../types";
import type it from "../it/errors-cab";

export default {
  "errors.validation.cab.condition_invalid": "The condition is not written correctly: use \"field: value\", one per line.",
  "errors.validation.cab.condition_unknown_fact": "The condition uses a piece of data the change does not have.",
  "errors.validation.cab.window_invalid": "The window is not valid: pick at least one day and a start time before the end time.",
  "errors.validation.cab.model_locked": "The model is already approved: reopen it as a draft to change it.",
  "errors.validation.cab.revocation_not_possible": "Only an approved model that is not already being revoked can have its revocation proposed.",
  "errors.validation.cab.outcome_not_allowed": "This item does not allow this outcome.",
} satisfies Translation<typeof it>;

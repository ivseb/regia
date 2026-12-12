// Budget in tranches (internal/modules/projects/tranche.go): the share beyond the released budget and the release of a tranche.
import type { Source } from "../types";

export default {
  "errors.validation.projects.part_over_unlocked": "With this share the parts reach {total}, but {unlocked} of the approved budget ({approved}) is released: this part can have at most {room}. To go further, ask whoever governs the budget to release another tranche.",
  "errors.validation.projects.tranche_amount": "The amount of the tranche must be greater than zero.",
  "errors.validation.projects.tranche_note": "The note is too long (at most {max} characters).",
  "errors.validation.projects.tranche_off": "The organization does not use the budget in tranches: the approved budget is already all available.",
  "errors.validation.projects.tranche_no_budget": "The project has no approved budget yet: there is nothing to release.",
  "errors.validation.projects.tranche_over_approved": "Tranches cannot exceed the approved budget ({approved}): {unlocked} already released, {room} still to release.",
  "errors.validation.projects.tranche_closed": "The project is closed or cancelled: no more tranches can be released.",
} satisfies Source;

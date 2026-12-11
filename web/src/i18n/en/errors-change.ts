import type { Translation } from "../types";
import type it from "../it/errors-change";

export default {
  "errors.validation.change.number_taken": "The number {number} already belongs to another change.",
  "errors.validation.change.application": "Pick applications from the catalog: an element of another type cannot be linked.",
  "errors.validation.change.window": "Invalid date and time: use the format 2026-12-12T22:00:00+01:00.",
  "errors.validation.change.plan_closed": "The window and the plan can be written while the change is \"Registrato\", that is before asking for authorization.",
  "errors.validation.change.window_order": "The end of the window must come after the start.",
  "errors.validation.change.verifications_closed": "Checks are recorded while the change is under observation.",
  "errors.validation.change.verification_outcome": "Outcome not allowed: to do, ok, ko or not applicable.",
  "errors.validation.change.verification_remove": "Only an item that has not been decided yet can be removed.",
  "errors.validation.change.links_closed": "Applications can be changed until the change is closed.",
} satisfies Translation<typeof it>;

import type { Translation } from "../types";
import type it from "../it/errors-percorso";

export default {
  "errors.validation.element.correct_phase_not_needed": "The request is not in a final or off-path stage, or it has no stage to go back to.",
  "errors.validation.element.correct_phase_target": "You can only go back to a stage the request has already been through.",
  "errors.validation.percorso.of_request": "The path belongs to a request or an impact.",
} satisfies Translation<typeof it>;

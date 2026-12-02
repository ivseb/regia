import type { Translation } from "../types";
import type it from "../it/errors-percorso";

export default {
  "errors.validation.element.correct_phase_not_needed": "There is no stage it has already been through to go back to.",
  "errors.validation.element.correct_phase_target": "You can only go back to a stage it has already been through.",
  "errors.validation.process.proposal_not_needed": "The process already has this update, or it is not needed in the current stage.",
  "errors.validation.percorso.of_request": "The path belongs to a request or an impact.",
} satisfies Translation<typeof it>;

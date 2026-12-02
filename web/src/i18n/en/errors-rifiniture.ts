// Errors of the polish after the fourth wave (see it/errors-rifiniture.ts).
import type { Translation } from "../types";
import type it from "../it/errors-rifiniture";

export default {
  "errors.validation.stakeholder_reason": "Say why you are changing or removing the role: the reason stays in the history.",
  "errors.validation.transition_warning_reason": "To go ahead despite the warnings, say why: the reason stays in the history.",
} satisfies Translation<typeof it>;

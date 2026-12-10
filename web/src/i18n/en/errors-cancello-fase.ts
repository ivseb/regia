// Phase gate error: wording for non-technical people (see it/errors-cancello-fase.ts).
import type { Translation } from "../types";
import type it from "../it/errors-cancello-fase";

export default {
  "errors.validation.transition_gate": "You cannot move to the next phase yet: something is missing. The items to complete are listed under the step button; fix them and try again.",
} satisfies Translation<typeof it>;

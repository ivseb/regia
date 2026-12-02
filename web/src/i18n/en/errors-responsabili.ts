import type { Translation } from "../types";
import type it from "../it/errors-responsabili";

export default {
  "errors.validation.responsabili.area": "Choose a valid area.",
  "errors.validation.responsabili.kind": "This area does not have that type of object.",
  "errors.validation.responsabili.key": "Choose an object, or leave the whole area.",
  "errors.validation.responsabili.owner": "Choose a group or a person, not both.",
} satisfies Translation<typeof it>;

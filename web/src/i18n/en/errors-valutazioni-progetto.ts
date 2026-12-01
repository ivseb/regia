import type { Translation } from "../types";
import type it from "../it/errors-valutazioni-progetto";

export default {
  "errors.validation.reviews.scope_mismatch": "The type “{name}” does not open here: check its scope (request and impact, or project and work package).",
  "errors.validation.reviews.wp_not_of_project": "The work package is not part of this project.",
} satisfies Translation<typeof it>;

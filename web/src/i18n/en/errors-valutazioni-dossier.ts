import type { Translation } from "../types";
import type it from "../it/errors-valutazioni-dossier";

export default {
  "errors.validation.requirements.wp_not_of_project": "The work package is not part of this project.",
  "errors.validation.reviews.output_answer_type": "The field “{field}” is not compatible with the question “{question}”.",
  "errors.validation.reviews.output_answer_unknown": "The question “{question}” does not exist in the published template.",
  "errors.validation.reviews.revisit_none": "The assessment is not marked for review.",
} satisfies Translation<typeof it>;

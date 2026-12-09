// Messaggi di validazione dei campi di uscita e della forzatura dell'esito.
import type { Translation } from "../types";
import type it from "../it/errors-valutazione-uscite";

export default {
  "errors.validation.reviews.outcome_override_reason": "The questionnaire suggested a different outcome: write in the reason why you change it.",
  "errors.validation.reviews.output_too_many": "Too many fields to write: 20 at most.",
  "errors.validation.reviews.output_field_unknown": "The field “{field}” does not belong to an item this review applies to.",
  "errors.validation.reviews.output_field_repeated": "The field “{field}” is written by two entries: keep one.",
  "errors.validation.reviews.output_source_invalid": "Where to take the value from is not valid: choose the outcome, the score, the percentage or an answer.",
  "errors.validation.reviews.output_numeric": "The score is written in a numeric field or in a choice field with bands: “{field}” is neither.",
  "errors.validation.reviews.output_no_options": "The field “{field}” has no options: remove the translation.",
  "errors.validation.reviews.output_map_required": "The field “{field}” is a choice field: say which option to write.",
  "errors.validation.reviews.output_option_unknown": "“{option}” is not an option of the field “{field}”.",
  "errors.validation.reviews.output_outcome_unknown": "The outcome “{outcome}” is not one of this review type's outcomes.",
  "errors.validation.reviews.output_band_invalid": "The band “{band}” must be a number: the lowest value of the band.",
  "errors.validation.rule.review_unknown": "The review type of the “a review is concluded” event does not exist.",
} satisfies Translation<typeof it>;

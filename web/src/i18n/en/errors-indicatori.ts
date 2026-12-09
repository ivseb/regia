import type { Translation } from "../types";
import type it from "../it/errors-indicatori";

export default {
  "errors.validation.indicatori.measure_required": "Choose the measure.",
  "errors.validation.indicatori.measure_unknown": "The measure “{measure}” is not in this installation's catalogue.",
  "errors.validation.indicatori.param_invalid": "The value of the parameter “{param}” is not one of the allowed ones.",
  "errors.validation.indicatori.query_invalid": "The search is not valid: {detail}",
  "errors.validation.indicatori.key_taken": "An indicator with the key “{key}” already exists.",
  "errors.validation.indicatori.key_fixed": "An indicator's key cannot be changed.",
  "errors.validation.indicatori.key_invalid": "The key uses lowercase letters, digits and underscores and starts with a letter.",
  "errors.validation.indicatori.aggregate_invalid": "Choose how it is calculated: count, ratio, average or maximum.",
  "errors.validation.indicatori.unit_invalid": "Choose the unit: percentage, number or days.",
  "errors.validation.indicatori.period_invalid": "Choose the indicator's period.",
  "errors.validation.indicatori.direction_invalid": "Say whether a higher value is better or worse.",
  "errors.validation.indicatori.denominator_required": "A ratio needs a denominator: choose the measure to divide by.",
  "errors.validation.indicatori.breakdown_unsupported": "This measure cannot be broken down by a field.",
  "errors.validation.indicatori.threshold_range": "The threshold goes from 0 to 1000.",
} satisfies Translation<typeof it>;

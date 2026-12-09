// Validation errors of calculated fields (see it/errors-campi-calcolati.ts).
import type { Translation } from "../types";
import type it from "../it/errors-campi-calcolati";

export default {
  "errors.validation.fields.computed_readonly": "A calculated field is not typed in: it is worked out from the other fields. To change it, override the value and write the reason.",
  "errors.validation.fields.override_reason_required": "To override the value you need to write the reason.",
  "errors.validation.fields.override_value": "The overridden value is not valid: pick one of the field's values, or a number for a percentage.",
  "errors.validation.fields.formula_required": "A calculated field needs a formula.",
  "errors.validation.fields.formula_kind": "The calculation is a two-way table or a percentage.",
  "errors.validation.fields.formula_field": "A field named in the formula does not exist.",
  "errors.validation.fields.formula_enum": "Rows and columns must be list fields with a single value.",
  "errors.validation.fields.formula_numeric": "The chosen field is not numeric.",
  "errors.validation.fields.formula_options": "Enter the possible results.",
  "errors.validation.fields.formula_cell": "The table names a row or a column that no longer exists: reopen the table and fix it.",
  "errors.validation.fields.formula_cell_value": "A table cell has a value that is not among the possible results.",
  "errors.validation.fields.formula_rate": "Give the percentage or the field that holds it, not both.",
  "errors.validation.fields.formula_cycle": "The formula creates a loop: a field would end up depending on itself.",
} satisfies Translation<typeof it>;

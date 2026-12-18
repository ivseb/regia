// Traduzione inglese di it/settings-computed-fields.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-computed-fields";

export default {
  "settings.fields.dataType.computed": "Calculated",
  "settings.fields.dataTypeExample.computed":
    "a project's security class, worked out from the type of change and the criticality; the testing estimate as a percentage of the development estimate",
  "settings.computedFields.formula": "How it is calculated",
  "settings.computedFields.intro":
    "The value is not typed in: it is worked out from the other fields on the page and updates by itself when they change. Anyone with a reason can override it from the page, writing why.",
  "settings.computedFields.kind": "Kind of calculation",
  "settings.computedFields.chooseKind": "Choose the calculation",
  "settings.computedFields.kindMatrix": "Two-way table",
  "settings.computedFields.kindPercent": "Percentage of another field",
  "settings.computedFields.rows": "Rows field",
  "settings.computedFields.cols": "Columns field",
  "settings.computedFields.chooseField": "Choose a field",
  "settings.computedFields.listHint":
    "List fields with a single value work. If the one you need is missing, create it in Fields first.",
  "settings.computedFields.resultOptions": "Possible results",
  "settings.computedFields.resultOptionsHint":
    "One per line, for example the security classes. You then pick them in each cell of the table.",
  "settings.computedFields.table": "Table",
  "settings.computedFields.tableHint": "Pick the result for each pair. A cell left empty gives an empty value.",
  "settings.computedFields.cell": "Result for {row} and {col}",
  "settings.computedFields.of": "Percentage of",
  "settings.computedFields.ofHint":
    "A numeric field: a number, a duration or an amount. It can also be another calculated field that is a percentage.",
  "settings.computedFields.rate": "How much",
  "settings.computedFields.rateFixed": "A fixed percentage",
  "settings.computedFields.rateField": "The percentage written in a field",
} satisfies Translation<typeof it>;

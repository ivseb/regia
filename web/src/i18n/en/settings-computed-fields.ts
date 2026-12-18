// Traduzione inglese di it/settings-computed-fields.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-computed-fields";

export default {
  "settings.fields.dataType.computed": "Calculated",
  "settings.fields.dataTypeExample.computed":
    "a project's security class, worked out from the type of change and the criticality; the testing estimate as a percentage of the development estimate",
  "settings.campiCalcolati.formula": "How it is calculated",
  "settings.campiCalcolati.intro":
    "The value is not typed in: it is worked out from the other fields on the page and updates by itself when they change. Anyone with a reason can override it from the page, writing why.",
  "settings.campiCalcolati.kind": "Kind of calculation",
  "settings.campiCalcolati.chooseKind": "Choose the calculation",
  "settings.campiCalcolati.kindMatrix": "Two-way table",
  "settings.campiCalcolati.kindPercent": "Percentage of another field",
  "settings.campiCalcolati.rows": "Rows field",
  "settings.campiCalcolati.cols": "Columns field",
  "settings.campiCalcolati.chooseField": "Choose a field",
  "settings.campiCalcolati.listHint":
    "List fields with a single value work. If the one you need is missing, create it in Fields first.",
  "settings.campiCalcolati.resultOptions": "Possible results",
  "settings.campiCalcolati.resultOptionsHint":
    "One per line, for example the security classes. You then pick them in each cell of the table.",
  "settings.campiCalcolati.table": "Table",
  "settings.campiCalcolati.tableHint": "Pick the result for each pair. A cell left empty gives an empty value.",
  "settings.campiCalcolati.cell": "Result for {row} and {col}",
  "settings.campiCalcolati.of": "Percentage of",
  "settings.campiCalcolati.ofHint":
    "A numeric field: a number, a duration or an amount. It can also be another calculated field that is a percentage.",
  "settings.campiCalcolati.rate": "How much",
  "settings.campiCalcolati.rateFixed": "A fixed percentage",
  "settings.campiCalcolati.rateField": "The percentage written in a field",
} satisfies Translation<typeof it>;

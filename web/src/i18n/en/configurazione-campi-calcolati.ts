// Configuration → Fields: the calculated field, with the two-way table and the percentage (see it/configurazione-campi-calcolati.ts).
import type { Translation } from "../types";
import type it from "../it/configurazione-campi-calcolati";

export default {
  "configurazione.fields.dataType.computed": "Calculated",
  "configurazione.fields.dataTypeExample.computed":
    "a project's security class, worked out from the type of change and the criticality; the testing estimate as a percentage of the development estimate",
  "configurazione.campiCalcolati.formula": "How it is calculated",
  "configurazione.campiCalcolati.intro":
    "The value is not typed in: it is worked out from the other fields on the page and updates by itself when they change. Anyone with a reason can override it from the page, writing why.",
  "configurazione.campiCalcolati.kind": "Kind of calculation",
  "configurazione.campiCalcolati.chooseKind": "Choose the calculation",
  "configurazione.campiCalcolati.kindMatrix": "Two-way table",
  "configurazione.campiCalcolati.kindPercent": "Percentage of another field",
  "configurazione.campiCalcolati.rows": "Rows field",
  "configurazione.campiCalcolati.cols": "Columns field",
  "configurazione.campiCalcolati.chooseField": "Choose a field",
  "configurazione.campiCalcolati.listHint":
    "List fields with a single value work. If the one you need is missing, create it in Fields first.",
  "configurazione.campiCalcolati.resultOptions": "Possible results",
  "configurazione.campiCalcolati.resultOptionsHint":
    "One per line, for example the security classes. You then pick them in each cell of the table.",
  "configurazione.campiCalcolati.table": "Table",
  "configurazione.campiCalcolati.tableHint": "Pick the result for each pair. A cell left empty gives an empty value.",
  "configurazione.campiCalcolati.cell": "Result for {row} and {col}",
  "configurazione.campiCalcolati.of": "Percentage of",
  "configurazione.campiCalcolati.ofHint":
    "A numeric field: a number, a duration or an amount. It can also be another calculated field that is a percentage.",
  "configurazione.campiCalcolati.rate": "How much",
  "configurazione.campiCalcolati.rateFixed": "A fixed percentage",
  "configurazione.campiCalcolati.rateField": "The percentage written in a field",
} satisfies Translation<typeof it>;

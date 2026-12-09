// Item page: the calculated field, where it comes from and the justified override (see it/scheda-campi-calcolati.ts).
import type { Translation } from "../types";
import type it from "../it/scheda-campi-calcolati";

export default {
  "scheda.calcolato.matrixFrom": "Calculated from {rows} × {cols}",
  "scheda.calcolato.percentOf": "Calculated: {rate}% of {name}",
  "scheda.calcolato.percentFromField": "Calculated: {rate} (as %) of {name}",
  "scheda.calcolato.forced": "Value overridden by hand. Reason: {reason}",
  "scheda.calcolato.force": "Override the value",
  "scheda.calcolato.changeForce": "Change the override",
  "scheda.calcolato.revert": "Back to the calculation",
  "scheda.calcolato.forcedValue": "Overridden value",
  "scheda.calcolato.reason": "Reason",
  "scheda.calcolato.reasonHint": "Required: it stays in the history and in the log.",
  "scheda.calcolato.confirm": "Override the value",
  "scheda.calcolato.historyForced": "overrode “{name}” to {value}. Reason: {reason}",
  "scheda.calcolato.historyReverted": "put “{name}” back to the calculated value",
} satisfies Translation<typeof it>;

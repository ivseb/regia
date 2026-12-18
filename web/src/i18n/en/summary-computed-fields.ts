// Traduzione inglese di it/summary-computed-fields.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/summary-computed-fields";

export default {
  "summary.calculated.matrixFrom": "Calculated from {rows} × {cols}",
  "summary.calculated.percentOf": "Calculated: {rate}% of {name}",
  "summary.calculated.percentFromField": "Calculated: {rate} (as %) of {name}",
  "summary.calculated.forced": "Value overridden by hand. Reason: {reason}",
  "summary.calculated.force": "Override the value",
  "summary.calculated.changeForce": "Change the override",
  "summary.calculated.revert": "Back to the calculation",
  "summary.calculated.forcedValue": "Overridden value",
  "summary.calculated.reason": "Reason",
  "summary.calculated.reasonHint": "Required: it stays in the history and in the log.",
  "summary.calculated.confirm": "Override the value",
  "summary.calculated.historyForced": "overrode “{name}” to {value}. Reason: {reason}",
  "summary.calculated.historyReverted": "put “{name}” back to the calculated value",
} satisfies Translation<typeof it>;

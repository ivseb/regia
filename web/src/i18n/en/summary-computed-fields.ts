// Traduzione inglese di it/summary-computed-fields.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/summary-computed-fields";

export default {
  "summary.calcolato.matrixFrom": "Calculated from {rows} × {cols}",
  "summary.calcolato.percentOf": "Calculated: {rate}% of {name}",
  "summary.calcolato.percentFromField": "Calculated: {rate} (as %) of {name}",
  "summary.calcolato.forced": "Value overridden by hand. Reason: {reason}",
  "summary.calcolato.force": "Override the value",
  "summary.calcolato.changeForce": "Change the override",
  "summary.calcolato.revert": "Back to the calculation",
  "summary.calcolato.forcedValue": "Overridden value",
  "summary.calcolato.reason": "Reason",
  "summary.calcolato.reasonHint": "Required: it stays in the history and in the log.",
  "summary.calcolato.confirm": "Override the value",
  "summary.calcolato.historyForced": "overrode “{name}” to {value}. Reason: {reason}",
  "summary.calcolato.historyReverted": "put “{name}” back to the calculated value",
} satisfies Translation<typeof it>;

// Scheda dell'elemento: il campo calcolato, con da cosa viene e la forzatura motivata (fields.tsx, ElementSections.tsx).
import type { Source } from "../types";

export default {
  "summary.calculated.matrixFrom": "Calcolato da {rows} × {cols}",
  "summary.calculated.percentOf": "Calcolato: {rate}% di {name}",
  "summary.calculated.percentFromField": "Calcolato: {rate} (in %) di {name}",
  "summary.calculated.forced": "Valore forzato a mano. Motivo: {reason}",
  "summary.calculated.force": "Forza il valore",
  "summary.calculated.changeForce": "Cambia la forzatura",
  "summary.calculated.revert": "Torna al calcolo",
  "summary.calculated.forcedValue": "Valore forzato",
  "summary.calculated.reason": "Motivo",
  "summary.calculated.reasonHint": "Obbligatorio: resta nella storia e nel registro.",
  "summary.calculated.confirm": "Forza il valore",
  "summary.calculated.historyForced": "ha forzato «{name}» a {value}. Motivo: {reason}",
  "summary.calculated.historyReverted": "ha rimesso «{name}» al valore calcolato",
} satisfies Source;

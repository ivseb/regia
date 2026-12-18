// Scheda dell'elemento: il campo calcolato, con da cosa viene e la forzatura motivata (fields.tsx, ElementSections.tsx).
import type { Source } from "../types";

export default {
  "summary.calcolato.matrixFrom": "Calcolato da {rows} × {cols}",
  "summary.calcolato.percentOf": "Calcolato: {rate}% di {name}",
  "summary.calcolato.percentFromField": "Calcolato: {rate} (in %) di {name}",
  "summary.calcolato.forced": "Valore forzato a mano. Motivo: {reason}",
  "summary.calcolato.force": "Forza il valore",
  "summary.calcolato.changeForce": "Cambia la forzatura",
  "summary.calcolato.revert": "Torna al calcolo",
  "summary.calcolato.forcedValue": "Valore forzato",
  "summary.calcolato.reason": "Motivo",
  "summary.calcolato.reasonHint": "Obbligatorio: resta nella storia e nel registro.",
  "summary.calcolato.confirm": "Forza il valore",
  "summary.calcolato.historyForced": "ha forzato «{name}» a {value}. Motivo: {reason}",
  "summary.calcolato.historyReverted": "ha rimesso «{name}» al valore calcolato",
} satisfies Source;

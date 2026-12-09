// Scheda dell'elemento: il campo calcolato, con da cosa viene e la forzatura motivata (fields.tsx, ElementSections.tsx).
import type { Source } from "../types";

export default {
  "scheda.calcolato.matrixFrom": "Calcolato da {rows} × {cols}",
  "scheda.calcolato.percentOf": "Calcolato: {rate}% di {name}",
  "scheda.calcolato.percentFromField": "Calcolato: {rate} (in %) di {name}",
  "scheda.calcolato.forced": "Valore forzato a mano. Motivo: {reason}",
  "scheda.calcolato.force": "Forza il valore",
  "scheda.calcolato.changeForce": "Cambia la forzatura",
  "scheda.calcolato.revert": "Torna al calcolo",
  "scheda.calcolato.forcedValue": "Valore forzato",
  "scheda.calcolato.reason": "Motivo",
  "scheda.calcolato.reasonHint": "Obbligatorio: resta nella storia e nel registro.",
  "scheda.calcolato.confirm": "Forza il valore",
  "scheda.calcolato.historyForced": "ha forzato «{name}» a {value}. Motivo: {reason}",
  "scheda.calcolato.historyReverted": "ha rimesso «{name}» al valore calcolato",
} satisfies Source;

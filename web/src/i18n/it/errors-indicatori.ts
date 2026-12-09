// Errori degli indicatori e del monitoraggio (ondata 5, C15).
import type { Source } from "../types";

export default {
  "errors.validation.indicatori.measure_required": "Scegli la misura.",
  "errors.validation.indicatori.measure_unknown": "La misura «{measure}» non c'è nel catalogo di questa installazione.",
  "errors.validation.indicatori.param_invalid": "Il valore del parametro «{param}» non è tra quelli ammessi.",
  "errors.validation.indicatori.query_invalid": "La ricerca non è valida: {detail}",
  "errors.validation.indicatori.key_taken": "Esiste già un indicatore con la chiave «{key}».",
  "errors.validation.indicatori.key_fixed": "La chiave di un indicatore non si cambia.",
  "errors.validation.indicatori.key_invalid": "La chiave usa minuscole, cifre e trattini bassi e comincia con una lettera.",
  "errors.validation.indicatori.aggregate_invalid": "Scegli come si calcola: conteggio, rapporto, media o massimo.",
  "errors.validation.indicatori.unit_invalid": "Scegli l'unità: percentuale, numero o giorni.",
  "errors.validation.indicatori.period_invalid": "Scegli il periodo dell'indicatore.",
  "errors.validation.indicatori.direction_invalid": "Dì se un valore più alto è meglio o peggio.",
  "errors.validation.indicatori.denominator_required": "Un rapporto ha bisogno di un denominatore: scegli la misura su cui dividere.",
  "errors.validation.indicatori.breakdown_unsupported": "Questa misura non si può scomporre per un campo.",
  "errors.validation.indicatori.threshold_range": "La soglia va da 0 a 1000.",
} satisfies Source;

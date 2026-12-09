// Messaggi di validazione dei campi di uscita e della forzatura dell'esito.
import type { Source } from "../types";

export default {
  "errors.validation.reviews.outcome_override_reason": "Il questionario proponeva un altro esito: scrivi nella motivazione perché lo cambi.",
  "errors.validation.reviews.output_too_many": "Troppi campi da scrivere: al massimo 20.",
  "errors.validation.reviews.output_field_unknown": "Il campo «{field}» non è di un elemento a cui si applica questa valutazione.",
  "errors.validation.reviews.output_field_repeated": "Il campo «{field}» è scritto da due voci: tienine una.",
  "errors.validation.reviews.output_source_invalid": "Da dove prendere il valore non è valido: scegli l'esito, il punteggio, la percentuale o una risposta.",
  "errors.validation.reviews.output_numeric": "Il punteggio si scrive in un campo numerico o in un campo a scelta con le fasce: «{field}» non lo è.",
  "errors.validation.reviews.output_no_options": "Il campo «{field}» non ha opzioni: togli la traduzione.",
  "errors.validation.reviews.output_map_required": "Il campo «{field}» è a scelta: indica quale opzione scrivere.",
  "errors.validation.reviews.output_option_unknown": "«{option}» non è un'opzione del campo «{field}».",
  "errors.validation.reviews.output_outcome_unknown": "L'esito «{outcome}» non è tra quelli di questo tipo di valutazione.",
  "errors.validation.reviews.output_band_invalid": "La fascia «{band}» deve essere un numero: il minimo della fascia.",
  "errors.validation.rule.review_unknown": "Il tipo di valutazione dell'evento «si conclude la valutazione» non esiste.",
} satisfies Source;

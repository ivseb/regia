// Errori di validazione dei campi calcolati (engine/fields_calcolati.go).
import type { Source } from "../types";

export default {
  "errors.validation.fields.computed_readonly": "Un campo calcolato non si scrive a mano: si ricava dagli altri campi. Per cambiarlo si forza il valore, scrivendo il motivo.",
  "errors.validation.fields.override_reason_required": "Per forzare il valore serve scrivere il motivo.",
  "errors.validation.fields.override_value": "Il valore forzato non è valido: scegli uno dei valori del campo, o un numero per una percentuale.",
  "errors.validation.fields.formula_required": "Un campo calcolato ha bisogno di una formula.",
  "errors.validation.fields.formula_kind": "Il calcolo è una tabella a due entrate o una percentuale.",
  "errors.validation.fields.formula_field": "Un campo citato nella formula non esiste.",
  "errors.validation.fields.formula_enum": "Righe e colonne devono essere campi a elenco con un solo valore.",
  "errors.validation.fields.formula_numeric": "Il campo scelto non è numerico.",
  "errors.validation.fields.formula_options": "Indica i valori possibili del risultato.",
  "errors.validation.fields.formula_cell": "La tabella cita una riga o una colonna che non esiste più: riapri la tabella e correggila.",
  "errors.validation.fields.formula_cell_value": "Una casella della tabella ha un valore che non è tra i valori possibili del risultato.",
  "errors.validation.fields.formula_rate": "Indica la percentuale oppure il campo che la contiene, non tutti e due.",
  "errors.validation.fields.formula_cycle": "La formula crea un giro: un campo finirebbe per dipendere da se stesso.",
} satisfies Source;

// Configurazione → Campi: il campo calcolato, con la tabella a due entrate e la percentuale
// (pages/elements/FormulaEditor.tsx, engine/fields_computed.go).
import type { Source } from "../types";

export default {
  "settings.fields.dataType.computed": "Calcolato",
  "settings.fields.dataTypeExample.computed":
    "la classe di sicurezza di un progetto, ricavata dal tipo di intervento e dalla criticità; la stima del collaudo come percentuale della stima di sviluppo",
  "settings.computedFields.formula": "Come si calcola",
  "settings.computedFields.intro":
    "Il valore non si scrive a mano: si ricava dagli altri campi della scheda e si aggiorna da solo quando cambiano. Chi ha un motivo può forzarlo dalla scheda, scrivendo perché.",
  "settings.computedFields.kind": "Tipo di calcolo",
  "settings.computedFields.chooseKind": "Scegli il calcolo",
  "settings.computedFields.kindMatrix": "Tabella a due entrate",
  "settings.computedFields.kindPercent": "Percentuale di un altro campo",
  "settings.computedFields.rows": "Campo delle righe",
  "settings.computedFields.cols": "Campo delle colonne",
  "settings.computedFields.chooseField": "Scegli un campo",
  "settings.computedFields.listHint":
    "Vanno bene i campi a elenco con un solo valore. Se manca quello che ti serve, crealo prima in Campi.",
  "settings.computedFields.resultOptions": "Valori possibili del risultato",
  "settings.computedFields.resultOptionsHint":
    "Uno per riga, per esempio le classi di sicurezza. Poi li scegli in ogni casella della tabella.",
  "settings.computedFields.table": "Tabella",
  "settings.computedFields.tableHint":
    "Per ogni coppia scegli il risultato. Una casella lasciata vuota dà un valore vuoto.",
  "settings.computedFields.cell": "Risultato per {row} e {col}",
  "settings.computedFields.of": "Percentuale di",
  "settings.computedFields.ofHint":
    "Un campo numerico: un numero, una durata o un importo. Può essere anche un altro campo calcolato con una percentuale.",
  "settings.computedFields.rate": "Quanto",
  "settings.computedFields.rateFixed": "Una percentuale fissa",
  "settings.computedFields.rateField": "La percentuale scritta in un campo",
} satisfies Source;

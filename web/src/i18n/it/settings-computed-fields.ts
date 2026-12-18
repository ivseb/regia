// Configurazione → Campi: il campo calcolato, con la tabella a due entrate e la percentuale
// (pages/FormulaEditor.tsx, engine/fields_computed.go).
import type { Source } from "../types";

export default {
  "settings.fields.dataType.computed": "Calcolato",
  "settings.fields.dataTypeExample.computed":
    "la classe di sicurezza di un progetto, ricavata dal tipo di intervento e dalla criticità; la stima del collaudo come percentuale della stima di sviluppo",
  "settings.campiCalcolati.formula": "Come si calcola",
  "settings.campiCalcolati.intro":
    "Il valore non si scrive a mano: si ricava dagli altri campi della scheda e si aggiorna da solo quando cambiano. Chi ha un motivo può forzarlo dalla scheda, scrivendo perché.",
  "settings.campiCalcolati.kind": "Tipo di calcolo",
  "settings.campiCalcolati.chooseKind": "Scegli il calcolo",
  "settings.campiCalcolati.kindMatrix": "Tabella a due entrate",
  "settings.campiCalcolati.kindPercent": "Percentuale di un altro campo",
  "settings.campiCalcolati.rows": "Campo delle righe",
  "settings.campiCalcolati.cols": "Campo delle colonne",
  "settings.campiCalcolati.chooseField": "Scegli un campo",
  "settings.campiCalcolati.listHint":
    "Vanno bene i campi a elenco con un solo valore. Se manca quello che ti serve, crealo prima in Campi.",
  "settings.campiCalcolati.resultOptions": "Valori possibili del risultato",
  "settings.campiCalcolati.resultOptionsHint":
    "Uno per riga, per esempio le classi di sicurezza. Poi li scegli in ogni casella della tabella.",
  "settings.campiCalcolati.table": "Tabella",
  "settings.campiCalcolati.tableHint":
    "Per ogni coppia scegli il risultato. Una casella lasciata vuota dà un valore vuoto.",
  "settings.campiCalcolati.cell": "Risultato per {row} e {col}",
  "settings.campiCalcolati.of": "Percentuale di",
  "settings.campiCalcolati.ofHint":
    "Un campo numerico: un numero, una durata o un importo. Può essere anche un altro campo calcolato con una percentuale.",
  "settings.campiCalcolati.rate": "Quanto",
  "settings.campiCalcolati.rateFixed": "Una percentuale fissa",
  "settings.campiCalcolati.rateField": "La percentuale scritta in un campo",
} satisfies Source;

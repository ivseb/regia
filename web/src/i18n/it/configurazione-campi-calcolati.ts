// Configurazione → Campi: il campo calcolato, con la tabella a due entrate e la percentuale
// (pages/FormulaEditor.tsx, engine/fields_calcolati.go).
import type { Source } from "../types";

export default {
  "configurazione.fields.dataType.computed": "Calcolato",
  "configurazione.fields.dataTypeExample.computed":
    "la classe di sicurezza di un progetto, ricavata dal tipo di intervento e dalla criticità; la stima del collaudo come percentuale della stima di sviluppo",
  "configurazione.campiCalcolati.formula": "Come si calcola",
  "configurazione.campiCalcolati.intro":
    "Il valore non si scrive a mano: si ricava dagli altri campi della scheda e si aggiorna da solo quando cambiano. Chi ha un motivo può forzarlo dalla scheda, scrivendo perché.",
  "configurazione.campiCalcolati.kind": "Tipo di calcolo",
  "configurazione.campiCalcolati.chooseKind": "Scegli il calcolo",
  "configurazione.campiCalcolati.kindMatrix": "Tabella a due entrate",
  "configurazione.campiCalcolati.kindPercent": "Percentuale di un altro campo",
  "configurazione.campiCalcolati.rows": "Campo delle righe",
  "configurazione.campiCalcolati.cols": "Campo delle colonne",
  "configurazione.campiCalcolati.chooseField": "Scegli un campo",
  "configurazione.campiCalcolati.listHint":
    "Vanno bene i campi a elenco con un solo valore. Se manca quello che ti serve, crealo prima in Campi.",
  "configurazione.campiCalcolati.resultOptions": "Valori possibili del risultato",
  "configurazione.campiCalcolati.resultOptionsHint":
    "Uno per riga, per esempio le classi di sicurezza. Poi li scegli in ogni casella della tabella.",
  "configurazione.campiCalcolati.table": "Tabella",
  "configurazione.campiCalcolati.tableHint":
    "Per ogni coppia scegli il risultato. Una casella lasciata vuota dà un valore vuoto.",
  "configurazione.campiCalcolati.cell": "Risultato per {row} e {col}",
  "configurazione.campiCalcolati.of": "Percentuale di",
  "configurazione.campiCalcolati.ofHint":
    "Un campo numerico: un numero, una durata o un importo. Può essere anche un altro campo calcolato con una percentuale.",
  "configurazione.campiCalcolati.rate": "Quanto",
  "configurazione.campiCalcolati.rateFixed": "Una percentuale fissa",
  "configurazione.campiCalcolati.rateField": "La percentuale scritta in un campo",
} satisfies Source;

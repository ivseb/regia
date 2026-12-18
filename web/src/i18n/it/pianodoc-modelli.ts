// Modelli di piano: duplicare un modello, chiave generata dal nome, una riga per ogni fase dei modelli di sistema.
import type { Source } from "../types";

export default {
  "pianodoc.tpl.duplicate": "Duplica",
  "pianodoc.tpl.duplicateOf": "Duplica: {name}",
  "pianodoc.tpl.copyName": "{name} (copia)",
  "pianodoc.tpl.keyAuto": "Si compila dal nome; la puoi cambiare finché non salvi. Dopo non si cambia più.",
  "pianodoc.tpl.buildHint":
    "«Realizzazione» segna la fase in cui si costruisce: i work package nati dagli impatti della richiesta vanno in quella fase.",
  "pianodoc.tpl.systemHint": "I modelli di sistema non si modificano: per cambiare le fasi duplicane uno e adattalo.",
  "pianodoc.tpl.fase.Analisi": "Si capisce cosa serve e si fissa l'ambito.",
  "pianodoc.tpl.fase.Disegno": "Si progetta la soluzione prima di costruirla.",
  "pianodoc.tpl.fase.Sviluppo": "Si costruisce; qui vanno i work package nati dalla richiesta.",
  "pianodoc.tpl.fase.Realizzazione": "Si costruisce; qui vanno i work package nati dalla richiesta.",
  "pianodoc.tpl.fase.Test": "Si verifica che funzioni come previsto.",
  "pianodoc.tpl.fase.Collaudo": "Chi riceve il lavoro lo prova e lo accetta.",
  "pianodoc.tpl.fase.Rilascio": "Si mette in esercizio.",
  "pianodoc.tpl.fase.Gara": "Si sceglie il fornitore.",
  "pianodoc.tpl.fase.Esecuzione": "Il fornitore realizza quanto contrattato; qui vanno i work package.",
  "pianodoc.tpl.fase.Accettazione": "Si verifica quanto consegnato e si chiude il contratto.",
  "pianodoc.tpl.when": "Serve quando",
  "pianodoc.tpl.always": "sempre",
  "pianodoc.tpl.onlyIf": "solo se {when}",
  "pianodoc.tpl.whenEdit": "Cambia",
  "pianodoc.tpl.whenClose": "Chiudi",
  "pianodoc.tpl.whenEditOf": "Cambia quando serve la fase {name}",
  "pianodoc.tpl.whenHint":
    "Per esempio: Dimensione del progetto è Grande. Il progetto nasce con tutte le fasi; quando il dato si compila, quelle che non servono escono e, se il dato cambia, rientrano. Una fase non esce se il progetto è già partito o se dentro c'è lavoro, una milestone o un documento richiesto.",
  "pianodoc.history.phase_added": "Fase rientrata nel piano: {document}",
  "pianodoc.history.phase_skipped": "Fase uscita dal piano, non serve a questo progetto: {document}",
  "pianodoc.tpl.fasi": "Cosa si fa in ogni fase",
} satisfies Source;

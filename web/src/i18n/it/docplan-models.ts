// Modelli di piano: duplicare un modello, chiave generata dal nome, una riga per ogni fase dei modelli di sistema.
import type { Source } from "../types";

export default {
  "docplan.tpl.duplicate": "Duplica",
  "docplan.tpl.duplicateOf": "Duplica: {name}",
  "docplan.tpl.copyName": "{name} (copia)",
  "docplan.tpl.keyAuto": "Si compila dal nome; la puoi cambiare finché non salvi. Dopo non si cambia più.",
  "docplan.tpl.buildHint":
    "«Realizzazione» segna la fase in cui si costruisce: i work package nati dagli impatti della richiesta vanno in quella fase.",
  "docplan.tpl.systemHint": "I modelli di sistema non si modificano: per cambiare le fasi duplicane uno e adattalo.",
  "docplan.tpl.fase.Analisi": "Si capisce cosa serve e si fissa l'ambito.",
  "docplan.tpl.fase.Disegno": "Si progetta la soluzione prima di costruirla.",
  "docplan.tpl.fase.Sviluppo": "Si costruisce; qui vanno i work package nati dalla richiesta.",
  "docplan.tpl.fase.Realizzazione": "Si costruisce; qui vanno i work package nati dalla richiesta.",
  "docplan.tpl.fase.Test": "Si verifica che funzioni come previsto.",
  "docplan.tpl.fase.Collaudo": "Chi riceve il lavoro lo prova e lo accetta.",
  "docplan.tpl.fase.Rilascio": "Si mette in esercizio.",
  "docplan.tpl.fase.Gara": "Si sceglie il fornitore.",
  "docplan.tpl.fase.Esecuzione": "Il fornitore realizza quanto contrattato; qui vanno i work package.",
  "docplan.tpl.fase.Accettazione": "Si verifica quanto consegnato e si chiude il contratto.",
  "docplan.tpl.when": "Serve quando",
  "docplan.tpl.always": "sempre",
  "docplan.tpl.onlyIf": "solo se {when}",
  "docplan.tpl.whenEdit": "Cambia",
  "docplan.tpl.whenClose": "Chiudi",
  "docplan.tpl.whenEditOf": "Cambia quando serve la fase {name}",
  "docplan.tpl.whenHint":
    "Per esempio: Dimensione del progetto è Grande. Il progetto nasce con tutte le fasi; quando il dato si compila, quelle che non servono escono e, se il dato cambia, rientrano. Una fase non esce se il progetto è già partito o se dentro c'è lavoro, una milestone o un documento richiesto.",
  "docplan.history.phase_added": "Fase rientrata nel piano: {document}",
  "docplan.history.phase_skipped": "Fase uscita dal piano, non serve a questo progetto: {document}",
  "docplan.tpl.fasi": "Cosa si fa in ogni fase",
} satisfies Source;

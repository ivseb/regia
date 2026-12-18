// Campi di uscita delle valutazioni e evento «si conclude la valutazione».
import type { Translation } from "../types";
import type it from "../it/configurazione-valutazione-uscite";

export default {
  "configurazione.reviewUscite.riepilogo": "When concluded it writes in the fields: {fields}.",
  "configurazione.reviewUscite.titolo": "What it writes on the item",
  "configurazione.reviewUscite.aiuto":
    "When the review is concluded it can fill in a field of the request, project or work package by itself. Nobody has to copy the outcome by hand, and process rules can react to the conclusion.",
  "configurazione.reviewUscite.nulla": "For now the review writes nothing.",
  "configurazione.reviewUscite.aggiungi": "Add a field to write",
  "configurazione.reviewUscite.nessunCampo":
    "No suitable fields: add them under Configuration, Fields, on the item type of the review.",
  "configurazione.reviewUscite.quandoConclude": "When the review is concluded, write in the field",
  "configurazione.reviewUscite.valore": "the value:",
  "configurazione.reviewUscite.campo": "Field to write (entry {n})",
  "configurazione.reviewUscite.origine": "What to write (entry {n})",
  "configurazione.reviewUscite.src.outcome": "the outcome",
  "configurazione.reviewUscite.src.percent": "the score percentage",
  "configurazione.reviewUscite.src.score": "the score",
  "configurazione.reviewUscite.src.answer": "the answer to “{q}”",
  "configurazione.reviewUscite.nonScrivere": "write nothing",
  "configurazione.reviewUscite.seEsito": "If the outcome is “{outcome}”, write",
  "configurazione.reviewUscite.opzioneEsito": "Option to write if the outcome is {outcome}",
  "configurazione.reviewUscite.scriveNomeEsito": "The field gets the name of the outcome as it is.",
  "configurazione.reviewUscite.scriveNumero": "The field gets the number as it is.",
  "configurazione.reviewUscite.scriveRisposta": "The field gets the answer as it is.",
  "configurazione.reviewUscite.daNumero": "From",
  "configurazione.reviewUscite.minimoFascia": "Lowest value of the band ({unit})",
  "configurazione.reviewUscite.inSu": "{unit} and above, write",
  "configurazione.reviewUscite.unitaPercento": "percent",
  "configurazione.reviewUscite.unitaPunti": "points",
  "configurazione.reviewUscite.opzioneFascia": "Option to write from the band starting at {from}",
  "configurazione.reviewUscite.aggiungiFascia": "Add a band",
  "configurazione.reviewUscite.seRisposta": "If the answer is",
  "configurazione.reviewUscite.rispostaN": "Answer {n}",
  "configurazione.reviewUscite.opzioneRisposta": "Option to write if the answer is {from}",
  "configurazione.reviewUscite.aggiungiRisposta": "Add an answer",
  "configurazione.regole.evento.sceltaValutazione": "a review is concluded…",
  "configurazione.regole.evento.tipoValutazione": "Review type",
  "configurazione.regole.evento.valutazioneOgni": "any review",
  "configurazione.regole.evento.valutazione": "the “{review}” review is concluded",
  "configurazione.regole.evento.valutazioneQualsiasi": "any review is concluded",
} satisfies Translation<typeof it>;

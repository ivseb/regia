// Traduzione inglese di it/settings-assessment-exits.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-assessment-exits";

export default {
  "settings.reviewUscite.riepilogo": "When concluded it writes in the fields: {fields}.",
  "settings.reviewUscite.titolo": "What it writes on the item",
  "settings.reviewUscite.aiuto":
    "When the review is concluded it can fill in a field of the request, project or work package by itself. Nobody has to copy the outcome by hand, and process rules can react to the conclusion.",
  "settings.reviewUscite.nulla": "For now the review writes nothing.",
  "settings.reviewUscite.aggiungi": "Add a field to write",
  "settings.reviewUscite.nessunCampo":
    "No suitable fields: add them under Configuration, Fields, on the item type of the review.",
  "settings.reviewUscite.quandoConclude": "When the review is concluded, write in the field",
  "settings.reviewUscite.valore": "the value:",
  "settings.reviewUscite.campo": "Field to write (entry {n})",
  "settings.reviewUscite.origine": "What to write (entry {n})",
  "settings.reviewUscite.src.outcome": "the outcome",
  "settings.reviewUscite.src.percent": "the score percentage",
  "settings.reviewUscite.src.score": "the score",
  "settings.reviewUscite.src.answer": "the answer to “{q}”",
  "settings.reviewUscite.nonScrivere": "write nothing",
  "settings.reviewUscite.seEsito": "If the outcome is “{outcome}”, write",
  "settings.reviewUscite.opzioneEsito": "Option to write if the outcome is {outcome}",
  "settings.reviewUscite.scriveNomeEsito": "The field gets the name of the outcome as it is.",
  "settings.reviewUscite.scriveNumero": "The field gets the number as it is.",
  "settings.reviewUscite.scriveRisposta": "The field gets the answer as it is.",
  "settings.reviewUscite.daNumero": "From",
  "settings.reviewUscite.minimoFascia": "Lowest value of the band ({unit})",
  "settings.reviewUscite.inSu": "{unit} and above, write",
  "settings.reviewUscite.unitaPercento": "percent",
  "settings.reviewUscite.unitaPunti": "points",
  "settings.reviewUscite.opzioneFascia": "Option to write from the band starting at {from}",
  "settings.reviewUscite.aggiungiFascia": "Add a band",
  "settings.reviewUscite.seRisposta": "If the answer is",
  "settings.reviewUscite.rispostaN": "Answer {n}",
  "settings.reviewUscite.opzioneRisposta": "Option to write if the answer is {from}",
  "settings.reviewUscite.aggiungiRisposta": "Add an answer",
  "settings.regole.evento.sceltaValutazione": "a review is concluded…",
  "settings.regole.evento.tipoValutazione": "Review type",
  "settings.regole.evento.valutazioneOgni": "any review",
  "settings.regole.evento.valutazione": "the “{review}” review is concluded",
  "settings.regole.evento.valutazioneQualsiasi": "any review is concluded",
} satisfies Translation<typeof it>;

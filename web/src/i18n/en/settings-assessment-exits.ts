// Traduzione inglese di it/settings-assessment-exits.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-assessment-exits";

export default {
  "settings.reviewOutputs.riepilogo": "When concluded it writes in the fields: {fields}.",
  "settings.reviewOutputs.titolo": "What it writes on the item",
  "settings.reviewOutputs.aiuto":
    "When the review is concluded it can fill in a field of the request, project or work package by itself. Nobody has to copy the outcome by hand, and process rules can react to the conclusion.",
  "settings.reviewOutputs.nulla": "For now the review writes nothing.",
  "settings.reviewOutputs.add": "Add a field to write",
  "settings.reviewOutputs.noField":
    "No suitable fields: add them under Configuration, Fields, on the item type of the review.",
  "settings.reviewOutputs.whenItEnds": "When the review is concluded, write in the field",
  "settings.reviewOutputs.valore": "the value:",
  "settings.reviewOutputs.campo": "Field to write (entry {n})",
  "settings.reviewOutputs.origine": "What to write (entry {n})",
  "settings.reviewOutputs.src.outcome": "the outcome",
  "settings.reviewOutputs.src.percent": "the score percentage",
  "settings.reviewOutputs.src.score": "the score",
  "settings.reviewOutputs.src.answer": "the answer to “{q}”",
  "settings.reviewOutputs.doNotWrite": "write nothing",
  "settings.reviewOutputs.ifOutcome": "If the outcome is “{outcome}”, write",
  "settings.reviewOutputs.outcomeOption": "Option to write if the outcome is {outcome}",
  "settings.reviewOutputs.writesNameOutcome": "The field gets the name of the outcome as it is.",
  "settings.reviewOutputs.scriveNumero": "The field gets the number as it is.",
  "settings.reviewOutputs.writesAnswer": "The field gets the answer as it is.",
  "settings.reviewOutputs.daNumero": "From",
  "settings.reviewOutputs.bandMinimum": "Lowest value of the band ({unit})",
  "settings.reviewOutputs.inSu": "{unit} and above, write",
  "settings.reviewOutputs.unitPercent": "percent",
  "settings.reviewOutputs.unitPoints": "points",
  "settings.reviewOutputs.bandOption": "Option to write from the band starting at {from}",
  "settings.reviewOutputs.addBand": "Add a band",
  "settings.reviewOutputs.ifAnswer": "If the answer is",
  "settings.reviewOutputs.answerN": "Answer {n}",
  "settings.reviewOutputs.answerOption": "Option to write if the answer is {from}",
  "settings.reviewOutputs.addAnswer": "Add an answer",
  "settings.regole.evento.assessmentChoice": "a review is concluded…",
  "settings.regole.evento.assessmentType": "Review type",
  "settings.regole.evento.assessmentEvery": "any review",
  "settings.regole.evento.valutazione": "the “{review}” review is concluded",
  "settings.regole.evento.assessmentAny": "any review is concluded",
} satisfies Translation<typeof it>;

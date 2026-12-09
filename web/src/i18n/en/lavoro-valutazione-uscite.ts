// Forzatura motivata dell'esito e storia dei campi scritti dalla valutazione.
import type { Translation } from "../types";
import type it from "../it/lavoro-valutazione-uscite";

export default {
  "lavoro.reviews.hintOverride": "The questionnaire suggested “{proposed}”: write why you choose a different outcome.",
  "lavoro.reviews.overrideWhy": "The score suggests “{proposed}” and you choose “{chosen}”: a reason is required and stays in the history.",
  "lavoro.elementsections.h.reviewFieldsWritten": "the {what} review wrote these fields: {fields}",
} satisfies Translation<typeof it>;

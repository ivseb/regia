// Traduzione inglese di it/ai-questionnaires.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/ai-questionnaires";

export default {
  "ai.feature.questionnaires": "Prefilled questionnaires",
  "ai.feature.questionnaires.d":
    "Suggested answers for the questions of a section, each with its source: completed reviews, graph facts, Knowledge pages, attachments.",
  "ai.questionnaires.propose": "Suggest answers",
  "ai.questionnaires.proposeHelp":
    "The AI reads the completed reviews of the same application (and of similar ones), the graph facts, the linked pages and the attachments, and suggests an answer for the questions still empty. Nothing is saved until you accept it.",
  "ai.questionnaires.working": "Reading the sources and preparing the suggestions…",
  "ai.questionnaires.result": "{proposed} suggestions with a source, {none} to fill in by hand.",
  "ai.questionnaires.remaining": "{n} questions left: ask again to get suggestions for them.",
  "ai.questionnaires.acceptSection": "Accept the section's suggestions ({n})",
  "ai.questionnaires.confirmTitle":
    "These questions change the score or generate prescriptions and requirements. Read them again before accepting them all:",
  "ai.questionnaires.confirmAll": "Accept all",
  "ai.questionnaires.cancel": "Cancel",
  "ai.questionnaires.boxLabel": "AI suggestion",
  "ai.questionnaires.accept": "Accept",
  "ai.questionnaires.edit": "Edit",
  "ai.questionnaires.acceptEdited": "Accept with the change",
  "ai.questionnaires.discard": "Discard",
  "ai.questionnaires.none": "No source: fill it in by hand.",
  "ai.questionnaires.confidence.high": "high confidence",
  "ai.questionnaires.confidence.medium": "medium confidence",
  "ai.questionnaires.confidence.low": "low confidence",
  "ai.questionnaires.sources": "Sources:",
  "ai.questionnaires.source.answer": "confirmed answer in {key}",
  "ai.questionnaires.source.similar": "answer for {app} (similar application) in {key}",
  "ai.questionnaires.source.page": "page {key} «{title}»",
  "ai.questionnaires.source.fact": "{key}: {detail}",
  "ai.questionnaires.source.attachment": "attachment «{name}» of {key}",
  "ai.questionnaires.careful": "Look at it carefully before accepting it.",
} satisfies Translation<typeof it>;

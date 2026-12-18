// Traduzione inglese di it/ai-tab.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/ai-tab";

export default {
  "ai.feature.mancanze": "What is missing to decide",
  "ai.feature.mancanze.d":
    "Empty or inconsistent fields, expected links and open questions in comments, on an item's page.",

  "ai.card.title": "Assistant",
  "ai.card.note": "It reads only what you can see. Always review: nothing is written without you.",
  "ai.card.noteMasked": "It reads only what you can see, with personal data masked. Nothing is written without you.",
  "ai.card.summary": "Summarize",
  "ai.card.gaps": "What is missing to decide",
  "ai.card.draft": "Write a draft",
  "ai.card.draftKind": "Draft of",
  "ai.card.kindDraft.commento": "Comment",
  "ai.card.kindDraft.risposta": "Reply to the requester",
  "ai.card.kindDraft.descrizione": "Description",
  "ai.card.hint": "Instructions (optional)",
  "ai.card.hintPh": "For example: ask for the expected budget",
  "ai.card.write": "Write the draft",
  "ai.card.working": "The assistant is reading…",
  "ai.card.summaryTitle": "Summary",
  "ai.card.gapsTitle": "What is missing to decide",
  "ai.card.gaps.none": "Nothing obvious is missing: required fields are there and there are no open questions.",
  "ai.card.gaps.list": "Things that are missing or don't add up",
  "ai.card.kind.campo": "Field",
  "ai.card.kind.descrizione": "Description",
  "ai.card.kind.relazione": "Link",
  "ai.card.kind.domanda": "Open question",
  "ai.card.kind.incoerenza": "To check",
  "ai.card.gap.toComment": "Go to {who}'s comment",
  "ai.card.gap.toDescription": "Go to the description",
  "ai.card.gap.toField": "Go to “{name}”",
  "ai.card.gap.byRegia": "Regia check",
  "ai.card.unverified": {
    one: "One entry mentioned a field, comment or item that does not exist: it was left without a link.",
    other: "{count} entries mentioned fields, comments or items that do not exist: they were left without a link.",
  },
  "ai.card.draftLabel.commento": "Draft comment",
  "ai.card.draftLabel.risposta": "Draft reply to the requester",
  "ai.card.draftLabel.descrizione": "Draft of the new description",
  "ai.card.draftReview":
    "Review and change it as you like: it is added only when you press the button, with your permissions.",
  "ai.card.insert.commento": "Post as a comment",
  "ai.card.insert.descrizione": "Replace the description",
  "ai.card.inserted.commento": "Comment posted.",
  "ai.card.inserted.descrizione": "Description updated.",
  "ai.card.discard": "Discard",

  "ai.triage.title": "Assistant",
  "ai.triage.run": "Look for duplicates and suggest fields",
  "ai.triage.help":
    "It looks for similar requests that might be the same one and suggests field values: you accept them one by one.",
  "ai.triage.none": {
    one: "No likely duplicate (one similar item checked) and no suggestion.",
    other: "No likely duplicate ({count} similar items checked) and no suggestion.",
  },
  "ai.triage.duplicates": "It may already exist",
  "ai.triage.fields": "Suggested values",
  "ai.triage.accept": "Accept",
  "ai.triage.acceptField": "Accept {name}: {value}",
  "ai.triage.accepted": "Accepted",
  "ai.triage.links": "Assets it may concern",
  "ai.triage.linksHelp": "The checked ones are cited in the request after saving.",
} satisfies Translation<typeof it>;

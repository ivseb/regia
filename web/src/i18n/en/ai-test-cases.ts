// Traduzione inglese di it/ai-test-cases.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/ai-test-cases";

export default {
  "ai.feature.casi_test": "Test cases from the story",
  "ai.feature.casi_test.d":
    "Test cases proposed from the story, acceptance criteria, linked requirements and bugs, without duplicating existing cases.",
  "ai.casiTest.title": "Cases proposed by the AI",
  "ai.casiTest.propose": "Propose test cases",
  "ai.casiTest.again": "Propose again",
  "ai.casiTest.help":
    "The AI reads the story, the acceptance criteria, the linked requirements and bugs and the cases that already verify it, and proposes up to six new cases. Nothing is created until you choose.",
  "ai.casiTest.working": "Reading the story and preparing the cases…",
  "ai.casiTest.result": "{n} cases proposed: tick the ones to create; title, preconditions and steps can be changed.",
  "ai.casiTest.nothing": "No new cases to propose.",
  "ai.casiTest.skipped": "{n} dropped by Regia (duplicates of existing cases or without steps).",
  "ai.casiTest.pick": 'Choose "{title}"',
  "ai.casiTest.edit": "Edit",
  "ai.casiTest.editDone": "Done",
  "ai.casiTest.titleLabel": "Case title",
  "ai.casiTest.preconditions": "Preconditions:",
  "ai.casiTest.data": "data: {data}",
  "ai.casiTest.confidence.alta": "high confidence",
  "ai.casiTest.confidence.media": "medium confidence",
  "ai.casiTest.confidence.bassa": "low confidence",
  "ai.casiTest.create": "Create the selected cases ({n})",
  "ai.casiTest.discard": "Discard",
  "ai.casiTest.note":
    'The cases are created in the story\'s space, as Draft, with the steps and the "verifies" relation; review and complete them from the test plan.',
  "ai.casiTest.created": "Created {n} cases:",
  "ai.casiTest.discarded": "{n} proposals discarded.",
  "ai.casiTest.failed": '"{title}" not created: {error}',
} satisfies Translation<typeof it>;

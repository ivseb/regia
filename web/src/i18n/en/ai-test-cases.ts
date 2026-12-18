// Traduzione inglese di it/ai-test-cases.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/ai-test-cases";

export default {
  "ai.feature.test_cases": "Test cases from the story",
  "ai.feature.test_cases.d":
    "Test cases proposed from the story, acceptance criteria, linked requirements and bugs, without duplicating existing cases.",
  "ai.testCases.title": "Cases proposed by the AI",
  "ai.testCases.propose": "Propose test cases",
  "ai.testCases.again": "Propose again",
  "ai.testCases.help":
    "The AI reads the story, the acceptance criteria, the linked requirements and bugs and the cases that already verify it, and proposes up to six new cases. Nothing is created until you choose.",
  "ai.testCases.working": "Reading the story and preparing the cases…",
  "ai.testCases.result": "{n} cases proposed: tick the ones to create; title, preconditions and steps can be changed.",
  "ai.testCases.nothing": "No new cases to propose.",
  "ai.testCases.skipped": "{n} dropped by Regia (duplicates of existing cases or without steps).",
  "ai.testCases.pick": 'Choose "{title}"',
  "ai.testCases.edit": "Edit",
  "ai.testCases.editDone": "Done",
  "ai.testCases.titleLabel": "Case title",
  "ai.testCases.preconditions": "Preconditions:",
  "ai.testCases.data": "data: {data}",
  "ai.testCases.confidence.high": "high confidence",
  "ai.testCases.confidence.medium": "medium confidence",
  "ai.testCases.confidence.low": "low confidence",
  "ai.testCases.create": "Create the selected cases ({n})",
  "ai.testCases.discard": "Discard",
  "ai.testCases.note":
    'The cases are created in the story\'s space, as Draft, with the steps and the "verifies" relation; review and complete them from the test plan.',
  "ai.testCases.created": "Created {n} cases:",
  "ai.testCases.discarded": "{n} proposals discarded.",
  "ai.testCases.failed": '"{title}" not created: {error}',
} satisfies Translation<typeof it>;

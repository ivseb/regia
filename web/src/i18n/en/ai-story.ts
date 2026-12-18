// Traduzione inglese di it/ai-story.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/ai-story";

export default {
  "ai.feature.stories": "Stories from the epic",
  "ai.feature.stories.d":
    "Stories with acceptance criteria and a rough estimate proposed from the epic, the originating request or project, the applications involved and the existing stories, without duplicates.",
  "ai.story.title": "Stories proposed by the AI",
  "ai.story.propose": "Propose the stories",
  "ai.story.again": "Propose again",
  "ai.story.help":
    "The AI reads the epic, where it comes from (impact and request or work package and project), the applications involved and the stories it already has, and proposes up to ten new stories with acceptance criteria. Nothing is created until you choose.",
  "ai.story.working": "Reading the epic and preparing the stories…",
  "ai.story.result":
    "{n} stories proposed: tick the ones to create; title, criteria, description and points can be changed.",
  "ai.story.nothing": "No new stories to propose.",
  "ai.story.read": "Read: {existing} existing stories, {applications} applications, origin: {origin}.",
  "ai.story.skipped": "{n} dropped by Regia (similar to existing stories or to other proposals, or without criteria).",
  "ai.story.pick": "Choose the story “{title}”",
  "ai.story.titleLabel": "Story title",
  "ai.story.confidence.high": "high confidence",
  "ai.story.confidence.medium": "medium confidence",
  "ai.story.confidence.low": "low confidence",
  "ai.story.points": "{n} points",
  "ai.story.pointsLabel": "Points (rough estimate)",
  "ai.story.criteria": "Acceptance criteria",
  "ai.story.criteriaHelp": "Markdown: one criterion per line, with a dash.",
  "ai.story.description": "Description",
  "ai.story.edit": "Edit",
  "ai.story.editDone": "Done",
  "ai.story.create": "Create the selected stories ({n})",
  "ai.story.discard": "Discard",
  "ai.story.note":
    "The stories are created under the epic, in its space, at the bottom of the backlog, with the criteria in the “Acceptance criteria” field.",
  "ai.story.noteNoField":
    "The stories are created under the epic, in its space, at the bottom of the backlog; the story has no criteria field, so they go into the description.",
  "ai.story.created": "Created {n} stories:",
  "ai.story.discarded": "{n} proposals discarded.",
  "ai.story.failed": "Story “{title}” not created: {error}",
} satisfies Translation<typeof it>;

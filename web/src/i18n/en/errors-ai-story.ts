import type { Translation } from "../types";
import type it from "../it/errors-ai-story";

export default {
  "errors.ai.stories_epic_only": "Stories are proposed for an epic.",
  "errors.validation.work.ai_stories_nothing": "Choose at least one proposal to create or discard.",
  "errors.validation.work.ai_story_title": "The story title is empty.",
  "errors.validation.work.ai_story_criteria": "The acceptance criteria are empty.",
  "errors.validation.work.ai_story_points": "Points go from 0 (excluded) to 100.",
} satisfies Translation<typeof it>;

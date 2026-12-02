import type { Translation } from "../types";
import type it from "../it/errors-processi";

export default {
  "errors.validation.process.priority_required": "The priority is required when the process has no condition: it applies to every item of the type.",
  "errors.validation.process.priority_negative": "The priority is a whole number, zero or positive.",
  "errors.validation.process.resume_not_needed": "The request isn't in a dead-end stage: there is nothing to enable.",
  "errors.validation.process.resume_draft_open": "The process has an open draft: publish or discard it from the process page, then try again.",
} satisfies Translation<typeof it>;

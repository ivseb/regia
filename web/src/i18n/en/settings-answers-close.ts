// Review type that nobody decides: the outcome calculated from the answers applies.
import type { Source } from "../types";

export default {
  "settings.review.answersClose.option": "Nobody: the outcome calculated from the answers applies",
  "settings.review.answersClose.hint":
    "When the person filling it in sends it, the review closes by itself. The team reviews it only if the outcome cannot be calculated or someone disagrees.",
  "settings.review.answersClose.summary": "Closes with the outcome calculated from the answers",
  "settings.review.answersClose.gap": "It does not always close by itself: {why}. In those cases the team reviews it.",
  "settings.review.answersClose.gap.unpublished": "the questionnaire template is not published",
  "settings.review.answersClose.gap.no_score": "the template has no thresholds, or no question gives points",
  "settings.review.answersClose.gap.unknown_outcome":
    "a threshold of the template leads to an outcome that is not here",
  "settings.review.answersClose.gap.low_scores": "below the lowest threshold the template proposes no outcome",
  "settings.review.answersClose.gap.directives":
    "the answers can propose directives, and there is not exactly one outcome “with directives” here",
  "settings.audit.action.review.close_by_answers": "Review closed with the outcome calculated from the answers",
} satisfies Source;

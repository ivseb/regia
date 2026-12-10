import type { Translation } from "../types";
import type it from "../it/configurazione-registro-valutazioni";

export default {
  "configurazione.audit.action.review.open": "Review opened",
  "configurazione.audit.action.review.decide": "Review decided",
  "configurazione.audit.action.review.not_needed": "Review no longer needed (process variant changed)",
  "configurazione.audit.action.review_config.import": "Review configuration imported",
  "configurazione.audit.action.review_team.create": "Review team created",
  "configurazione.audit.action.review_team.update": "Review team changed",
  "configurazione.audit.action.review_type.create": "Review type created",
  "configurazione.audit.action.review_type.update": "Review type changed",
  "configurazione.audit.action.questionnaire.draft": "Questionnaire draft saved",
  "configurazione.audit.action.questionnaire.discard": "Questionnaire draft discarded",
  "configurazione.audit.action.questionnaire.publish": "Questionnaire published",
  "configurazione.audit.action.scorecard.draft": "Scorecard draft saved",
  "configurazione.audit.action.scorecard.discard": "Scorecard draft discarded",
  "configurazione.audit.action.scorecard.publish": "Scorecard published",
  "configurazione.audit.action.scorecard.score": "Score given",
} satisfies Translation<typeof it>;

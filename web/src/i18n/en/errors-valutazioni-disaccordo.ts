// Errors of the disagreement on a review outcome.
import type { Source } from "../types";

export default {
  "errors.validation.reviews.dispute_not_concluded": "A disagreement is opened on the outcome of a concluded review that is still in force.",
  "errors.validation.reviews.dispute_open": "The disagreement is already open: it waits for the level above to decide.",
  "errors.validation.reviews.dispute_decided": "The level above has already decided on the disagreement. To redo the review, open a new one.",
  "errors.validation.reviews.dispute_subject_closed": "The request or project is closed: the outcome is no longer open to discussion.",
  "errors.validation.reviews.dispute_none": "There is no disagreement to decide on this review.",
} satisfies Source;

// Errors of the clarifications (C11, C12, C13).
import type { Source } from "../types";

export default {
  "errors.validation.report.clarify_closed": "The request is closed: there is nothing left to clarify.",
  "errors.validation.report.clarify_answered": "You have already answered this question.",
  "errors.validation.report.return_none": "The request was not sent back: there is no question to answer.",
} satisfies Source;

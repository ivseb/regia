// Validation messages for returning to the request and for the free condition without a single type in "Who approves".
import type { Source } from "../types";

export default {
  "errors.validation.ritorno.phase_unknown": "The phase \"{phase}\" does not exist in the request's process.",
  "errors.validation.ritorno.project_closed": "The project is already closed or cancelled.",
  "errors.validation.ritorno.not_configured": "Returning to the request is not set up: in the portal settings choose the phase the request goes back to for the business.",
  "errors.validation.ritorno.no_request": "The project has no open request to go back to.",
  "errors.validation.ritorno.request_closed": "The request is already closed.",
  "errors.validation.ritorno.already_open": "The request has already gone back to the business and is waiting for its decision.",
  "errors.validation.ritorno.transition_missing": "The process does not allow the move from \"{from}\" to \"{to}\": add it as a system transition or choose another phase.",
  "errors.validation.ritorno.nothing_to_decide": "The request is not waiting for any decision.",
  "errors.validation.ritorno.approval_phase_missing": "The request's process has no \"Approvazione\" phase.",
  "errors.validation.ritorno.project_cannot_cancel": "The project's process has no cancellation phase.",
  "errors.validation.ritorno.decision_pending": "The request is waiting for the business's decision: the business decides on closing from the portal.",
  "errors.validation.chi_approva.if_fact_not_common": "Rule {rule}: the data \"{fact}\" is not in every item being decided on. Choose among the common data.",
} satisfies Source;

// Errors of "I no longer need it" (C16) and "Propose to the committee" (C33).
import type { Translation } from "../types";
import type it from "../it/errors-ritiro-proposta";

export default {
  "errors.validation.report.close_already_closed": "The request is already closed.",
  "errors.validation.report.close_withdraw_direct": "From this phase you can withdraw the request yourself: no need to ask.",
  "errors.validation.report.close_already_asked": "You already asked to close it: wait for the reply.",
  "errors.validation.report.close_answered": "The closing request has already been decided.",
  "errors.validation.report.close_not_possible": "From this phase the request cannot be closed with a step: reply to the requester.",
  "errors.validation.report.nudge_no_follower": "The request has no follower yet: we will let you know when it is taken on.",
  "errors.validation.report.nudge_recent": "You already nudged in the last 24 hours: try again tomorrow.",
  "errors.validation.governance.proposal_no_officer": "“{body}” has neither a secretary nor a chair: set one in the body's configuration.",
  "errors.validation.governance.proposal_no_meeting": "“{body}” has no meetings scheduled: set one in the bodies calendar.",
  "errors.validation.governance.proposal_open": "{body}: the request has already been proposed and waits for the secretary.",
  "errors.validation.governance.proposal_closed": "The proposal has already been handled.",
} satisfies Translation<typeof it>;

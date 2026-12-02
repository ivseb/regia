import type { Translation } from "../types";
import type it from "../it/errors-sostituti";

export default {
  "errors.validation.delegation.self": "You can't be your own substitute: choose someone else.",
  "errors.validation.delegation.member_inactive": "{name} is not active in Regia: choose someone else.",
  "errors.validation.delegation.not_eligible": "{name} can't be a substitute: they only use the portal, are an auditor or are a service account.",
  "errors.validation.delegation.dates": "The last day comes before the first: check the dates.",
  "errors.validation.delegation.past": "The period is already over: choose dates from today onwards.",
  "errors.validation.delegation.too_long": "The period is too long: one year at most ({max} days).",
  "errors.validation.delegation.overlap": "There is already a substitute on those days: {name}, from {from} to {to}. Revoke it or change the dates.",
  "errors.validation.delegation.cycle": "{name} is away from {from} to {to} and their substitute is the very person now going away: two people can't substitute for each other in the same period.",
  "errors.validation.delegation.chain": "{name} is away from {from} to {to} ({substitute} substitutes for them): choose someone else or change the dates.",
  "errors.validation.delegation.ended": "This substitution is already over: there is nothing to revoke.",
} satisfies Translation<typeof it>;

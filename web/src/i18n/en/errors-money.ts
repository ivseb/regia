// Traduzione inglese di it/errors-money.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/errors-money";

export default {
  "errors.validation.finance.ask_no_approved":
    "The first budget is not approved yet: add the extra money there, or after it is signed.",
  "errors.validation.finance.ask_below_zero": "You cannot take away more than the budget is worth.",
  "errors.validation.finance.ask_not_waiting": "This request for money no longer has to be sent.",
  "errors.validation.finance.version_open":
    "There is already another version of this year's budget, in preparation or waiting to be signed: complete it or delete it before making a new one.",
  "errors.validation.finance.ask_hidden":
    "Whoever asks for the money has no access to this work's budget: whoever manages the budgets sends it for signature.",
  "errors.validation.finance.ask_deferred": "Whoever decides has put it off: {note}",
  "errors.validation.finance.ask_withdrawn": "The budget was withdrawn from signature: {note}",
  "errors.validation.sendback.business_closes":
    "The business decides whether this project closes: propose it, and the business will decide from the portal.",
} satisfies Translation<typeof it>;

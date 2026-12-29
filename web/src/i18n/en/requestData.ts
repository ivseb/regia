// Traduzione inglese di it/requestData.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/requestData";

export default {
  "requestData.edit": "Edit the data",
  "requestData.mandatory": "Regulatory obligation",
  "requestData.mandatoryLong": "It's a regulatory obligation (the request goes to the top of the ranking)",
  "requestData.deadline": "Regulatory deadline",
  "requestData.period": "Expected period",
  "requestData.periodTitle": "Rough estimate over time",
  "requestData.periodFrom": "From quarter",
  "requestData.periodTo": "To quarter",
  "requestData.periodFromPlan": "The dates come from the plan of the impacts: move them there.",
  "requestData.quarter": "Q{n} {year}",
  "requestData.periodSameYear": "Q{from} – Q{to} {year}",
  "requestData.periodRange": "{from} – {to}",
  "requestData.approved": "Approved amount",
  "requestData.yes": "yes",
  "requestData.no": "no",
  "requestData.clearHint":
    "To remove a date or an estimate, clear the field. Amounts are in euros: “200k” means 200,000.",
  "requestData.lockedTitle": "Locked in “{phase}”",
  "requestData.lockedUntil": "Editable until “{until}”",
  "requestData.over": "The new estimate is {amount} above the approved amount ({approved}): a new approval is needed.",
  "requestData.reason": "Why you're changing the data (optional, kept in the history)",
  "requestData.reasonRequired":
    "Why you're changing the data (required: the regulatory obligation changes, or the estimate of an approved request)",
  "requestData.history": "changed the demand data, reason “{reason}”",
  "requestData.historyOver":
    "raised the estimate to {estimate}, {excess} above the approved amount: a new approval is needed. Reason “{reason}”",
} satisfies Translation<typeof it>;

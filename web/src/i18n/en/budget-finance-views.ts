// Traduzione inglese di it/budget-finance-views.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/budget-finance-views";

export default {
  "budget.crumb.finance": "finance",
  "budget.finance.title": "Finance",
  "budget.versions.plain": "v{version}",
  "budget.versions.revised": "v{version} (revision)",
  "budget.versions.forecast": "v{version} (forecast)",
  "budget.sourceLink.auto": "Proposed from the unit of the request: {unit}.",
  "budget.sourceLink.no_unit": "The request does not say which unit it comes from: choose the area yourself.",
  "budget.sourceLink.no_node":
    "Neither the unit of the request nor the ones above it have a budget in this fiscal year: choose the area yourself.",
  "budget.sourceLink.no_room":
    "The unit of the request does not have enough money left: reduce the budget, choose another area or move money there from “Areas”.",
  "budget.sourceLinkAuto.noNodes":
    "No area has a budget in this fiscal year yet. You can still write the draft; budgets are assigned to areas in “Areas”.",

  "budget.whoDecides.estimate": "Request estimate: {range}.",
  "budget.whoDecides.estimateUsed":
    "The first line starts from the highest estimate: correct it or split it if needed.",
  "budget.whoDecides.noEstimate": "The request has no estimate yet: type the amount yourself.",
  "budget.whoDecides.decides": "Awaiting approval: {who} decides.",
  "budget.whoDecides.decidesHint":
    "They find it in their “To do”; once they decide, the outcome shows here and on the request.",
  "budget.whoDecides.approverRole": "{name} ({role})",
} satisfies Translation<typeof it>;

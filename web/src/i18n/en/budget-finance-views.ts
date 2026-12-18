// Traduzione inglese di it/budget-finance-views.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/budget-finance-views";

export default {
  "budget.crumb.finance": "finance / request budgets",
  "budget.crumb.budgetTree": "budget / budget by area",
  "budget.finance.title": "Finance",
  "budget.versions.plain": "v{version}",
  "budget.versions.revised": "v{version} (revision)",
  "budget.versions.forecast": "v{version} (forecast)",
  "budget.financeView.feeds": "This fiscal year feeds the available budget of the portfolio ({basis}).",
  "budget.financeView.manualBudget": "The portfolio uses a budget set by hand.",
  "budget.financeView.useForPortfolio": "Use this fiscal year for the portfolio",
  "budget.financeView.portfolioBudget": "Portfolio budget",
  "budget.sourceLink.auto": "Proposed from the requesting unit: {unit}.",
  "budget.sourceLink.change": "Change",
  "budget.sourceLink.no_unit": "The request has no requesting unit: pick the node by hand.",
  "budget.sourceLink.no_node":
    "Neither the requesting unit nor the units above it have a budget node in this fiscal year: pick the node by hand.",
  "budget.sourceLink.no_room":
    "The requesting unit's node does not have enough left for this budget: reduce it, pick another node, or ask for a transfer.",
  "budget.sourceLink.distributed": "Already given to the nodes below",
  "budget.sourceLinkAuto.noNodes":
    "This fiscal year has no node to draw from: the budget is created without one, or create the node first in «Budget by area».",

  "budget.whoDecides.estimate": "Request estimate: {range}.",
  "budget.whoDecides.estimateUsed":
    "The first line starts from the highest estimate: correct it or split it if needed.",
  "budget.whoDecides.noEstimate": "The request has no estimate yet: type the amount yourself.",
  "budget.whoDecides.decides": "Awaiting approval: {who} decides.",
  "budget.whoDecides.decidesHint":
    "They find it in their “To do”; once they decide, the outcome shows here and on the request.",
  "budget.whoDecides.approverRole": "{name} ({role})",
} satisfies Translation<typeof it>;

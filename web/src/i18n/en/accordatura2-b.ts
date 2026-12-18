import type { Translation } from "../types";
import type it from "../it/accordatura2-b";

export default {
  "accordatura2.b.crumb.portfolio": "portfolio",
  "accordatura2.b.view.main": "Ranking and scenarios",
  "accordatura2.b.row.up": "Move {key} up (now at position {n})",
  "accordatura2.b.row.down": "Move {key} down (now at position {n})",
  "accordatura2.b.fin.feeds": "This fiscal year feeds the available budget of the portfolio ({basis}).",
  "accordatura2.b.fin.manualBudget": "The portfolio uses a budget set by hand.",
  "accordatura2.b.fin.useForPortfolio": "Use this fiscal year for the portfolio",
  "accordatura2.b.fin.portfolioBudget": "Portfolio budget",
  "accordatura2.b.link.auto": "Proposed from the requesting unit: {unit}.",
  "accordatura2.b.link.change": "Change",
  "accordatura2.b.link.no_unit": "The request has no requesting unit: pick the node by hand.",
  "accordatura2.b.link.no_node":
    "Neither the requesting unit nor the units above it have a budget node in this fiscal year: pick the node by hand.",
  "accordatura2.b.link.no_room":
    "The requesting unit's node does not have enough left for this budget: reduce it, pick another node, or ask for a transfer.",
  "accordatura2.b.link.distributed": "Already given to the nodes below",
} satisfies Translation<typeof it>;

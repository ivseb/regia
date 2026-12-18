// Traduzione inglese di it/remedy.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/remedy";

export default {
  "remedy.estimate": "Update the estimate",
  "remedy.roles": "Assign {role}",
  "remedy.field": "Fill in the field",
  "remedy.tab": "Open {tab}",
  "remedy.budget": "Open the budget",
  "remedy.open": "Open",
  "remedy.project": "Open project {key}",
  "remedy.tabName.piano": "the plan",
  "remedy.tabName.analisi": "the analysis",
  "remedy.tabName.valutazioni": "the reviews",
  "remedy.tabName.requisiti": "the requirements",
  "remedy.tabName.dettagli": "the details",
  "remedy.tabName.approvazioni": "the approvals",
  "remedy.blockedBy": "For “{step}”:",
  "remedy.askBudget": "Ask finance for the budget",
  "remedy.askBudget.sent": {
    one: "Asked: finance has the notice and the item in “To do”.",
    other: "Asked: {count} finance people have the notice and the item in “To do”.",
  },
  "remedy.askBudget.already": "The budget was already asked for today: finance has the item in “To do”.",
  "remedy.askBudget.nobody":
    "Nobody can prepare the budget: ask an administrator of the organization to give someone the Finance role.",
} satisfies Translation<typeof it>;

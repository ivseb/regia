// Where to fix a blocking check (usability review, G4).
import type { Translation } from "../types";
import type it from "../it/rimedio";

export default {
  "rimedio.estimate": "Update the estimate",
  "rimedio.roles": "Assign {role}",
  "rimedio.field": "Fill in the field",
  "rimedio.tab": "Open {tab}",
  "rimedio.budget": "Open the budget",
  "rimedio.open": "Open",
  "rimedio.project": "Open project {key}",
  "rimedio.tabName.piano": "the plan",
  "rimedio.tabName.analisi": "the analysis",
  "rimedio.tabName.valutazioni": "the reviews",
  "rimedio.tabName.requisiti": "the requirements",
  "rimedio.tabName.dettagli": "the details",
  "rimedio.tabName.approvazioni": "the approvals",
  "rimedio.blockedBy": "For “{step}”:",
  "rimedio.askBudget": "Ask finance for the budget",
  "rimedio.askBudget.sent": {
    one: "Asked: finance has the notice and the item in “To do”.",
    other: "Asked: {count} finance people have the notice and the item in “To do”.",
  },
  "rimedio.askBudget.already": "The budget was already asked for today: finance has the item in “To do”.",
  "rimedio.askBudget.nobody":
    "Nobody can prepare the budget: ask an administrator of the organization to give someone the Finance role.",
} satisfies Translation<typeof it>;

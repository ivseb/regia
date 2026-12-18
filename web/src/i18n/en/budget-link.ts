// Traduzione inglese di it/budget-link.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/budget-link";

export default {
  "budget.link.label": "Draws from",
  "budget.link.none": "None: this budget doesn't use money already allocated to an area or a project",
  "budget.link.pick": "Choose a node",
  "budget.link.optionDetail": "{amount} available",
  "budget.link.thisElement": "Project node",
  "budget.link.noOptions":
    "This item has no node in the budget tree that you can see, in an open period of the fiscal year.",
  "budget.link.needsElement": "Type the item key to see the nodes it can draw from.",
  "budget.link.help":
    "Optional. Submitting and approving check that the budget fits the node's allocation; approval commits it.",
  "budget.link.allocated": "Allocated",
  "budget.link.others": "Already committed by others",
  "budget.link.available": "Available",
  "budget.link.uses": "This budget uses",
  "budget.link.after": "Left afterwards",
  "budget.link.exceeds": "The budget exceeds what is available by {amount}: submitting would be refused.",
  "budget.link.forecastNote": "A forecast to complete doesn't commit the node.",
  "budget.link.unlink": "Unlink",
  "budget.link.unlinkConfirm": "Yes, unlink",
  "budget.link.unlinkHelp":
    "Unlink the budget from the node? It will no longer commit the allocation. If the unit has an allocation in the fiscal year, the unlinked budget cannot be submitted until a node is chosen.",
  "budget.link.hidden": "Node not visible",
  "budget.link.hiddenHelp": "The budget draws from a node you can't see: its effect remains, the figures don't.",
  "budget.link.readOnly": "Only finance links a budget to a node.",
  "budget.link.noLink": "Doesn't use money already allocated to an area or a project",
  "budget.link.period": "Period {period}",
  "budget.link.linking": "Linking…",
  "budget.tab.budgets": "Project budgets",
  "budget.link.nodeEmpty": "No project budget draws from this node.",
  "budget.link.nodeHelp": 'Link one from the item\'s budget (the "Draws from" field).',
  "budget.link.col.element": "Item",
  "budget.link.col.version": "Version",
  "budget.link.col.status": "Status",
  "budget.link.col.total": "Total",
  "budget.link.col.committed": "Committed",
  "budget.link.nodeTotal": "Committed by budgets: {amount} of {allocated}",
  "budget.reqlink.title": "Budget and the node it draws from",
  "budget.reqlink.budget": "Budget {year} · {version}",
  "budget.reqlink.open": "Open in Finance",
  "budget.reqlink.empty":
    "This request has no budget yet: create it with «Prepare the budget»; the node it draws from is proposed from the requesting unit (you can change it).",
} satisfies Translation<typeof it>;

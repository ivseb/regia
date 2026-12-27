// Traduzione inglese di it/budget-link.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/budget-link";

export default {
  "budget.link.label": "Paying area",
  "budget.link.none": "None: the money doesn't come from the budget of an area",
  "budget.link.pick": "Choose the area",
  "budget.link.optionDetail": "{amount} free",
  "budget.link.thisElement": "Set aside for this work",
  "budget.link.help": "The budget can be sent for approval only if the area has enough money left.",
  "budget.link.allocated": "Assigned to the area",
  "budget.link.others": "Already taken by others",
  "budget.link.available": "Free",
  "budget.link.uses": "This budget",
  "budget.link.after": "Would be left",
  "budget.link.exceeds": "The area is {amount} short: the budget can't be sent for approval like this.",
  "budget.link.forecastNote": "A forecast takes no money from the area.",
  "budget.link.unlink": "Remove the area",
  "budget.link.unlinkConfirm": "Yes, remove the area",
  "budget.link.unlinkHelp":
    "The money becomes free for the area again. If the unit of the request has a budget of its own, an area must be chosen again before sending this one for approval.",
  "budget.link.hidden": "An area you can't see",
  "budget.link.hiddenHelp": "The money comes from an area you can't see: its figures are missing here.",
  "budget.link.readOnly": "Finance chooses the paying area.",
  "budget.link.noLink": "No area",
} satisfies Translation<typeof it>;

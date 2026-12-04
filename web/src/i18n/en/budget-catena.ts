import type { Translation } from "../types";
import type it from "../it/budget-catena";

export default {
  "budget.catena.label": "Budget and request are approved",
  "budget.catena.together": "Together",
  "budget.catena.separate": "Separately",
  "budget.catena.help": "Together: whoever approves the budget also approves the request, only once. Separately: two distinct approvals.",
} satisfies Translation<typeof it>;

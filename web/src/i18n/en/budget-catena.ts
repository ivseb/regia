import type { Translation } from "../types";
import type it from "../it/budget-catena";

export default {
  "budget.catena.label": "Budget and request are approved",
  "budget.catena.together": "Together",
  "budget.catena.separate": "Separately",
  "budget.catena.help":
    "Together: whoever already approved the budget does not approve the request again; anyone who did not (for example the committee) still decides. Separately: two distinct approvals.",
} satisfies Translation<typeof it>;

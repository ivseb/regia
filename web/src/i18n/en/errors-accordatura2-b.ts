// Errors of the single budget (accordatura 2 B, see it/errors-accordatura2-b.ts).
import type { Translation } from "../types";
import type it from "../it/errors-accordatura2-b";

export default {
  "errors.validation.finance.allocation_wrong_node": "The allocation must be the node of the budget's item or of a unit, in a period of the same fiscal year.",
} satisfies Translation<typeof it>;

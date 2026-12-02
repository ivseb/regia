import type { Translation } from "../types";
import type it from "../it/errors-unione";

export default {
  "errors.validation.budget.ask_approved": "The budget is already approved: there is no need to ask finance for it.",
} satisfies Translation<typeof it>;

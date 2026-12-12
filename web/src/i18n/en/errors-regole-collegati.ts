import type { Translation } from "../types";
import type it from "../it/errors-regole-collegati";

export default {
  "errors.validation.rule.ref_unknown": "A datum chosen to compare against does not exist for this type of element: choose another datum from the list.",
} satisfies Translation<typeof it>;

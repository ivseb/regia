import type { Translation } from "../types";
import type it from "../it/errors-riservatezza";

export default {
  "errors.validation.confidential_inherited": "The confidentiality comes from the parent request: change it there.",
  "errors.validation.group_not_found": "The group you chose doesn't exist.",
} satisfies Translation<typeof it>;

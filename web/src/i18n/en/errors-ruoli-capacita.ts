import type { Translation } from "../types";
import type it from "../it/errors-ruoli-capacita";

export default {
  "errors.validation.stakeholders.not_appointer": "Only the people named in the role's configuration (and the administrator) can assign this role.",
} satisfies Translation<typeof it>;

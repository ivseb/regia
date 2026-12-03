// Errors of the role editor on the card (internal/api/stakeholders.go).
import type { Translation } from "../types";
import type it from "../it/errors-ruoli";

export default {
  "errors.validation.stakeholder_holder": "Choose a person or a group.",
  "errors.validation.stakeholder_confidential": "The request has restricted access and the person you chose does not see it: add them to «Who sees it» first.",
} satisfies Translation<typeof it>;

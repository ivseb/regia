import type { Translation } from "../types";
import type it from "../it/errors-portale-ritorno";

export default {
  "errors.validation.portal.sponsor_member": "Choose an active person as sponsor.",
  "errors.validation.portal.sponsor_mode": "The sponsor choice is not valid.",
  "errors.validation.portal.edit_not_draft": "The request can be edited from the portal only until it has been taken on.",
} satisfies Translation<typeof it>;

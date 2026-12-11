// Errors of the reads per module (see it/errors-letture.ts).
import type { Translation } from "../types";
import type it from "../it/errors-letture";

export default {
  "errors.element.read_denied.risk": "You only see this risk in brief: opening it takes the “View risks” permission. Ask your organization's administrator.",
  "errors.element.read_denied.incident": "You only see this incident in brief: opening it takes the “View incidents” permission. Ask your organization's administrator.",
  "errors.element.read_denied.ict_provider": "You only see this provider's name: opening its page and contracts takes the “View providers and contracts” permission. Ask your organization's administrator.",
  "errors.element.read_denied": "You only see this item in brief: opening it takes the {perm} permission. Ask your organization's administrator.",
  "errors.auth.portal_only": "This page is not part of the portal.",
} satisfies Translation<typeof it>;

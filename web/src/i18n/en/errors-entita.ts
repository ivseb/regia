import type { Translation } from "../types";
import type it from "../it/errors-entita";

export default {
  // Errors
  "errors.validation.risk.entity_parent_self": "An entity cannot be its own parent.",
  "errors.validation.risk.entity_excluded_before_included": "The exclusion date is before the inclusion date.",
  "errors.validation.risk.notification_no_template": "This scheme has no notification template (DORA, NIS2 or voluntary notifications).",
  "errors.validation.risk.voluntary_mandatory": "The incident must already be notified under this regime.",
  "errors.validation.risk.voluntary_regime_inactive": "The DORA regime is not active in this organisation.",
} satisfies Translation<typeof it>;

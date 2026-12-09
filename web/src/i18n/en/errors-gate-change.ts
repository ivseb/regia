// Errors of the shared release freezes (internal/modules/devsecops/change_finestra.go).
import type { Translation } from "../types";
import type it from "../it/errors-gate-change";

export default {
  "errors.validation.devsecops.blackout_dates": "A freeze has invalid dates: use YYYY-MM-DD and a start date not after the end date.",
  "errors.validation.devsecops.blackout_envs": "At most 20 environments per freeze.",
} satisfies Translation<typeof it>;

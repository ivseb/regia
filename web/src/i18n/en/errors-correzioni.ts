// Errors of judged fixes (internal/modules/devsecops/fixes.go, fixview.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.fix_matrix": "Fill in the whole table: green, yellow or red for every path and severity.",
  "errors.validation.devsecops.fix_too_many": "At most {max} libraries per fix attempt.",
  "errors.validation.devsecops.fix_strategy": "Library {item}: invalid path (lockfile, direct, parent, major, override, base_image, os_packages, remove).",
  "errors.validation.devsecops.fix_not_pending": "This fix is not waiting for a sign-off.",
  "errors.validation.devsecops.fix_cannot_decide": "You cannot sign off this fix.",
  "errors.validation.devsecops.fix_red_security": "A red fix is signed off by security.",
  "errors.validation.devsecops.fix_same_person": "You have already signed: another person's sign-off is needed.",
  "errors.validation.devsecops.fix_not_withdrawable": "The fix is already closed: it cannot be withdrawn.",
} satisfies Source;

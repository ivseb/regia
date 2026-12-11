// Errori dei rilievi inseriti a mano (internal/modules/devsecops/vulnmanual.go, ops.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.manual_future": "The date of the finding cannot be in the future.",
  "errors.validation.devsecops.manual_duplicate": "This application already has a finding with this identifier.",
  "errors.validation.devsecops.manual_no_fix": "A finding added by hand has no service: the fix cannot be prepared from here.",
  "errors.validation.devsecops.manual_only": "Only findings written by hand or coming from a test can be corrected: the scanner's next report rewrites the others.",
  "errors.validation.devsecops.manual_closed": "The finding is closed: reopen it to correct it.",
} satisfies Source;

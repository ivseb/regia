// Audit log: judged fixes (internal/modules/devsecops/fixes.go, fixview.go).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.devsecops.fix_attempt": "Fix report received",
  "configurazione.audit.action.devsecops.fix_policy": "Fix policy changed",
  "configurazione.audit.action.devsecops.fix_decision": "Fix signed off or rejected",
  "configurazione.audit.action.devsecops.fix_withdraw": "Fix withdrawn",
} satisfies Source;

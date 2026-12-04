// Audit log: operations outside production (internal/modules/devsecops/ops.go, opsview.go).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.devsecops.ops_action": "Allowed action created or changed",
  "configurazione.audit.action.devsecops.ops_approve": "Action file approved",
  "configurazione.audit.action.devsecops.ops_revoke": "File approval removed",
  "configurazione.audit.action.devsecops.ops_check": "Action files checked",
  "configurazione.audit.action.devsecops.ops_settings": "Operation limits changed",
  "configurazione.audit.action.devsecops.ops_request": "Operation requested",
  "configurazione.audit.action.devsecops.ops_status": "Operation status updated by CI",
} satisfies Source;

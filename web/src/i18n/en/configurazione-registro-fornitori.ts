// Audit log: delegated suppliers and application assignments (internal/api/fornitori.go).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.supplier.create": "Supplier added",
  "configurazione.audit.action.supplier.update": "Supplier changed",
  "configurazione.audit.action.supplier.assign": "Application assigned to a supplier",
  "configurazione.audit.action.supplier.revoke": "Supplier assignment revoked",
} satisfies Source;

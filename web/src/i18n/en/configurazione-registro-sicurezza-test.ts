// Audit log: planned security tests and bulk actions on requirements.
import type { Translation } from "../types";
import type it from "../it/configurazione-registro-sicurezza-test";

export default {
  "configurazione.audit.action.sectest.supplier.assign": "Security test assigned to supplier",
  "configurazione.audit.action.sectest.supplier.take": "Security assignment accepted",
  "configurazione.audit.action.sectest.supplier.return": "Supplier report submitted",
  "configurazione.audit.action.sectest.supplier.approve": "Supplier report approved",
  "configurazione.audit.action.sectest.supplier.revoke": "Security assignment revoked",
  "configurazione.audit.action.sectest.setup": "Security tests set up",
  "configurazione.audit.action.sectest.create": "Security test requested",
  "configurazione.audit.action.sectest.update": "Security test changed",
  "configurazione.audit.action.sectest.checklist": "Test preparation checklist changed",
  "configurazione.audit.action.sectest.findings": "Test findings recorded",
  "configurazione.audit.action.sectest.config": "Security test configuration changed",
  "configurazione.audit.action.requirement.bulk_verified": "Requirements verified in bulk by a security test",
  "configurazione.audit.action.requirement.bulk_accept": "Requirements accepted in bulk",
  "configurazione.audit.action.requirement.bulk_ready": "Requirements marked as implemented in bulk",
} satisfies Translation<typeof it>;

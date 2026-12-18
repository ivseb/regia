import type { Translation } from "../types";
import type it from "../it/configurazione-registro-delivery";

export default {
  // Audit labels for field locks by stage (internal/engine/fields_blocks_settings.go).
  "configurazione.audit.action.field.lock": "A field's “editable up to” changed",
  "configurazione.audit.action.field.lock_proposal": "Stage lock proposal decided",

  "configurazione.audit.action.devsecops.change.verifications": "Change checks recorded",
  "configurazione.audit.action.devsecops.change.settings": "Default change checks updated",
  "configurazione.audit.action.devsecops.change.scope_review": "Change scope reviewed",
  "configurazione.audit.action.devsecops.change.applications": "Change applications changed",

  // Audit log: judged fixes (internal/modules/devsecops/fixes.go, fixview.go).
  "configurazione.audit.action.devsecops.fix_attempt": "Fix report received",
  "configurazione.audit.action.devsecops.fix_policy": "Fix policy changed",
  "configurazione.audit.action.devsecops.fix_decision": "Fix signed off or rejected",
  "configurazione.audit.action.devsecops.fix_withdraw": "Fix withdrawn",

  "configurazione.audit.action.devsecops.release_plan.update": "Planned release changed",
  "configurazione.audit.action.devsecops.release.manual": "Release declared by hand, without a pipeline",
  "configurazione.audit.action.devsecops.release.change": "Change of a release already out linked or replaced",
  "configurazione.audit.action.devsecops.release.void": "Manual release registration cancelled",

  // Audit log: planned security tests and bulk actions on requirements.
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

// Traduzione inglese di it/settings-log-delivery.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-log-delivery";

export default {
  "settings.audit.action.field.lock": "A field's “editable up to” changed",
  "settings.audit.action.field.lock_proposal": "Stage lock proposal decided",

  "settings.audit.action.devsecops.change.verifications": "Change checks recorded",
  "settings.audit.action.devsecops.change.settings": "Default change checks updated",
  "settings.audit.action.devsecops.change.scope_review": "Change scope reviewed",
  "settings.audit.action.devsecops.change.applications": "Change applications changed",

  "settings.audit.action.devsecops.fix_attempt": "Fix report received",
  "settings.audit.action.devsecops.fix_policy": "Fix policy changed",
  "settings.audit.action.devsecops.fix_decision": "Fix signed off or rejected",
  "settings.audit.action.devsecops.fix_withdraw": "Fix withdrawn",

  "settings.audit.action.devsecops.release_plan.update": "Planned release changed",
  "settings.audit.action.devsecops.release.manual": "Release declared by hand, without a pipeline",
  "settings.audit.action.devsecops.release.change": "Change of a release already out linked or replaced",
  "settings.audit.action.devsecops.release.void": "Manual release registration cancelled",

  "settings.audit.action.sectest.supplier.assign": "Security test assigned to supplier",
  "settings.audit.action.sectest.supplier.take": "Security assignment accepted",
  "settings.audit.action.sectest.supplier.return": "Supplier report submitted",
  "settings.audit.action.sectest.supplier.approve": "Supplier report approved",
  "settings.audit.action.sectest.supplier.revoke": "Security assignment revoked",
  "settings.audit.action.sectest.setup": "Security tests set up",
  "settings.audit.action.sectest.create": "Security test requested",
  "settings.audit.action.sectest.update": "Security test changed",
  "settings.audit.action.sectest.checklist": "Test preparation checklist changed",
  "settings.audit.action.sectest.findings": "Test findings recorded",
  "settings.audit.action.sectest.config": "Security test configuration changed",
  "settings.audit.action.requirement.bulk_verified": "Requirements verified in bulk by a security test",
  "settings.audit.action.requirement.bulk_accept": "Requirements accepted in bulk",
  "settings.audit.action.requirement.bulk_ready": "Requirements marked as implemented in bulk",
  "settings.audit.action.requirement.bulk_verify": "Requirements verified in bulk",
} satisfies Translation<typeof it>;

import type { Translation } from "../types";
import type it from "../it/configurazione-registro-ondata-compiti-b";

export default {
  "configurazione.audit.action.responsibilities.rules": "Responsibility rules updated",
  "configurazione.audit.action.responsibilities.review": "Administrative action reviewed",
  "configurazione.audit.action.responsibilities.tom": "Program and stream roles prepared",
  "configurazione.audit.action.devsecops.release_plan.duty": "Release window duties updated",

  "configurazione.audit.action.portfolio.value.plan": "Benefit target set",
  "configurazione.audit.action.portfolio.value.measure": "Investment outcome recorded",
  "configurazione.audit.action.portfolio.value.decide": "Decision on benefits recorded",
  "configurazione.audit.action.devsecops.release_plan.freeze": "Release scope frozen",
  "configurazione.audit.action.devsecops.release_plan.name": "Release name updated",
  "configurazione.audit.action.devsecops.release_item.confirm": "Release inclusion confirmed",

  "configurazione.audit.action.devsecops.asset_release.create": "Asset release planned",
  "configurazione.audit.action.devsecops.asset_release.update": "Asset release changed",
  "configurazione.audit.action.devsecops.asset_release.cancel": "Asset release cancelled",
  "configurazione.audit.action.devsecops.release_plan.create": "Release planned",
  "configurazione.audit.action.devsecops.release_plan.attach": "Planned release attached to the pipeline one",
  "configurazione.audit.action.devsecops.release_plan.cancel": "Planned release cancelled",
  "configurazione.audit.action.devsecops.release_item.add": "Item added by hand to a release",
  "configurazione.audit.action.devsecops.release_item.remove": "Item removed by hand from a release",
  "configurazione.audit.action.devsecops.asset_release.change": "Change of an asset release replaced",
} satisfies Translation<typeof it>;

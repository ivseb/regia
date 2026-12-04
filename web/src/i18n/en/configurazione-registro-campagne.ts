// Audit log: governed Renovate and campaigns (internal/modules/devsecops/renovate.go, campaigns.go).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.devsecops.campaign_open": "Campaign opened",
  "configurazione.audit.action.devsecops.campaign_close": "Campaign closed",
  "configurazione.audit.action.devsecops.recipe_save": "Recipe saved",
  "configurazione.audit.action.devsecops.renovate_policy": "Renovate policy changed",
  "configurazione.audit.action.devsecops.renovate_pr": "Renovate configuration proposed with a pull request",
  "configurazione.audit.action.devsecops.dependency_updates": "Dependency updates received",
} satisfies Source;

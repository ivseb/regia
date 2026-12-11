// Audit log: commands to change what is shown (manageable compliance, C8-C20).
import type { Translation } from "../types";
import type it from "../it/configurazione-registro-gestibile";

export default {
  "configurazione.audit.action.architecture.asset.kind": "Logical asset type changed",
  "configurazione.audit.action.devsecops.campaign_update": "Fix campaign edited",
  "configurazione.audit.action.devsecops.recipe_delete": "Fix recipe removed",
  "configurazione.audit.action.regulatory_notification.correct": "Regulatory notice submission corrected",
  "configurazione.audit.action.regulatory_notification.reopen": "Regulatory notice put back to do",
  "configurazione.audit.action.problem.work_link": "Work linked to a problem",
  "configurazione.audit.action.problem.work_unlink": "Link to work removed",
  "configurazione.audit.action.grc.evidence.update": "Evidence corrected",
  "configurazione.audit.action.grc.audit.engagement.update": "Audit engagement edited",
  "configurazione.audit.action.grc.audit.request.update": "Audit request edited",
  "configurazione.audit.action.grc.audit.finding.update": "Audit finding edited",
} satisfies Translation<typeof it>;

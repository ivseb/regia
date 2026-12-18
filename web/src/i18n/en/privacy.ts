// Traduzione inglese di it/privacy.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/privacy";

export default {
  "privacy.page.toAssess": "To assess ({n})",
  "privacy.page.toAssessHelp":
    "Incidents that touch an application with personal data or a processing activity and that nobody has assessed yet. There is no countdown until you decide it is a breach.",
  "privacy.page.toAssessList": "Incidents to assess",
  "privacy.page.others_m": "Other incidents",
  "privacy.page.andViolation": "It is a breach",
  "privacy.page.isNotViolation": "It is not a breach",
  "privacy.page.homeToAssess": "Incidents to assess",
  "privacy.page.valutaOra": "Assess the incidents",
  "privacy.page.incidentTitle": "Incident involving personal data, to assess",
  "privacy.page.incidentToAssess":
    "The DPO still has to decide whether this is a personal data breach. Until then there is no deadline.",
  "privacy.page.status.to_assess": "To assess",
  "privacy.page.status.none": "Not a breach",
  "privacy.page.notifToAssess": "<f>Incident involving personal data</f>: assess whether it is a breach",

  "privacy.breach.report": "Report a breach",
  "privacy.breach.aiuto":
    "An incident opens already marked as a personal data breach: the 72-hour limit starts from detection.",
  "privacy.breach.nota": "Personal data involved",
  "privacy.breach.noteExample": "E.g. email addresses and phone numbers of about 2,000 customers",
  "privacy.breach.registra": "Record the breach",
  "privacy.breach.fatto": "Breach recorded on incident {key}.",
  "privacy.breach.whoOpens":
    "A breach is recorded on an incident, and incidents are opened by the incident manager: {who}. Tell them what happened and when you found out: as soon as they open it the breach shows up here.",
  "privacy.breach.whoOpensNobody":
    "A breach is recorded on an incident, but nobody has the incident manager role: ask the administrator to assign it.",
} satisfies Translation<typeof it>;

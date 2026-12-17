import type { Translation } from "../types";
import type it from "../it/configurazione-registro-configurazione";

export default {
  // Audit log: the priority order of the areas touched (internal/modules/architecture/impacts_ordine.go).
  "configurazione.audit.action.impact.reorder": "Areas touched put in priority order",

  "configurazione.audit.areaLabel": "Area",
  "configurazione.audit.areaAll": "All areas",
  "configurazione.audit.area.processes": "Processes",
  "configurazione.audit.area.reviews": "Reviews and questionnaires",
  "configurazione.audit.area.requirements": "Requirements",
  "configurazione.audit.area.devsecops": "DevSecOps",
  "configurazione.audit.area.approvals": "Who approves",
  "configurazione.audit.area.portal": "Portal catalogue",
  "configurazione.audit.area.governance": "Governance bodies",
  "configurazione.audit.area.risks": "Risks",
  "configurazione.audit.area.grc": "Compliance, privacy and continuity",
  "configurazione.audit.area.finance": "Finance",
  "configurazione.audit.area.people": "People and access",
  "configurazione.audit.area.security": "Organisation security",
  "configurazione.audit.area.architecture": "Architecture",
  "configurazione.audit.area.knowledge": "Knowledge",
  "configurazione.audit.area.projects": "Projects and portfolio",
  "configurazione.audit.area.testing": "Testing",
  "configurazione.audit.area.ai": "Artificial intelligence",
  "configurazione.audit.area.organization": "Organisation, fields and imports",
  "configurazione.audit.area.calendars": "Company calendars",
  "configurazione.audit.area.contents": "Items, comments and hours",
  "configurazione.recenti.title": "Latest changes here",
  "configurazione.recenti.empty": "No change recorded yet.",
  "configurazione.recenti.system": "System",
  "configurazione.recenti.by": "{name}",
  "configurazione.recenti.details": "details",
  "configurazione.recenti.hideDetails": "Hide details",
  "configurazione.recenti.all": "See everything in the log",
  "configurazione.recenti.error": "I cannot read the latest changes.",

  "configurazione.audit.action.notification_rule.create": "Notice rule created",
  "configurazione.audit.action.notification_rule.update": "Notice rule changed",
  "configurazione.audit.action.notification_rule.delete": "Notice rule deleted",
} satisfies Translation<typeof it>;

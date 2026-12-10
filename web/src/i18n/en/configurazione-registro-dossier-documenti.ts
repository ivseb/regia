import type { Translation } from "../types";
import type it from "../it/configurazione-registro-dossier-documenti";

export default {
  "configurazione.audit.action.budget.return_unused": "Unused budget returned",
  "configurazione.audit.action.demand.return": "Request returned to the business",
  "configurazione.audit.action.demand.return.decide": "Business decision on the return",
  "configurazione.audit.action.demand.settings": "Demand settings changed",
  "configurazione.audit.action.pianodoc.complete": "Plan document completed",
  "configurazione.audit.action.pianodoc.config": "Document plan changed",
  "configurazione.audit.action.pianodoc.recalc": "Document plan recalculated",
  "configurazione.audit.action.pianodoc.required": "Document required by the plan",
  "configurazione.audit.action.process.variant": "Process variant changed",
  "configurazione.audit.action.project.close_return": "Project closed with budget returned",
  "configurazione.audit.action.projects.plan_template": "Plan template changed",
  "configurazione.audit.action.review.revisit": "Assessment to review again",
  "configurazione.audit.action.review.revisit_clear": "Assessment confirmed after a data change",
  "configurazione.audit.action.pianodoc.remind": "Plan document author reminded",
} satisfies Translation<typeof it>;

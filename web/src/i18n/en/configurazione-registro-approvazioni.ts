import type { Translation } from "../types";
import type it from "../it/configurazione-registro-approvazioni";

export default {
  "configurazione.audit.action.approval.open": "Approval opened",
  "configurazione.audit.action.approval.policy.update": "Approval policy changed",
  "configurazione.audit.action.approval.together": "Request approved together with the budget",
  "configurazione.audit.action.risk.norme.update": "Organisation regulations changed",
  "configurazione.audit.action.budget.approved_amount": "Approved amount set before the decision",
  "configurazione.audit.action.budget.reduce": "Budget reduced to the approved amount",
} satisfies Translation<typeof it>;

// Audit labels for withdrawing and reminding approvals and the budget check (usability review, first wave).
import type { Translation } from "../types";
import type it from "../it/configurazione-registro-ondata1b";

export default {
  "configurazione.audit.action.approval.withdraw": "Approval request withdrawn",
  "configurazione.audit.action.approval.remind": "Decision reminder sent",
  "configurazione.audit.action.budget.withdrawn": "Budget withdrawn from approval",
  "configurazione.audit.action.budget.transfer.cancelled": "Budget transfer withdrawn",
  "configurazione.audit.action.process.budget_check": "Budget check changed in the process",
  "configurazione.audit.action.demand.estimate_over_approved": "Estimate above the approved amount",
} satisfies Translation<typeof it>;

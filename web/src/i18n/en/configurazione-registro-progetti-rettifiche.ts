// Audit labels for projects and suppliers (usability review, third wave: G24, G25, G27).
import type { Translation } from "../types";
import type it from "../it/configurazione-registro-progetti-rettifiche";

export default {
  "configurazione.audit.action.plan.claim.revoke": "Progress claim acceptance revoked",
  "configurazione.audit.action.plan.deliverable.revoke": "Deliverable acceptance revoked",
  "configurazione.audit.action.plan.supplier.contact_invite": "Supplier contact invited",
  "configurazione.audit.action.project.deadline": "Project deadline changed",
} satisfies Translation<typeof it>;

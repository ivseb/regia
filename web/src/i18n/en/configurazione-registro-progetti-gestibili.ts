// Audit log labels for the manageable project pages.
import type { Translation } from "../types";
import type it from "../it/configurazione-registro-progetti-gestibili";

export default {
  "configurazione.audit.action.plan.epic.link": "Epic linked to a work package",
  "configurazione.audit.action.plan.epic.unlink": "Epic detached from a work package",
  "configurazione.audit.action.plan.deliverable.update": "Supplier deliverable edited",
  "configurazione.audit.action.project.request_remove": "Request removed from a project",
  "configurazione.audit.action.pianodoc.author": "Document plan author changed",
} satisfies Translation<typeof it>;

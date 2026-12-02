import type { Translation } from "../types";
import type it from "../it/configurazione-registro-portale";

export default {
  "configurazione.audit.action.portal.entry.create": "Portal entry created",
  "configurazione.audit.action.portal.edit": "Request edited from the portal",
  "configurazione.audit.action.portal.entry.update": "Portal entry changed",
  "configurazione.audit.action.portal.entry.publish": "Portal entry published",
  "configurazione.audit.action.portal.entry.discard": "Portal entry draft discarded",
  "configurazione.audit.action.portal.entry.reorder": "Portal entry order changed",
  "configurazione.audit.action.portal.settings.update": "Portal settings changed",
  "configurazione.audit.action.portal.submit": "Request submitted from the portal",
  "configurazione.audit.action.portal.support": "Help request from the portal",
  "configurazione.audit.action.report.settings.update": "Report settings changed",
} satisfies Translation<typeof it>;

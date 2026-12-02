import type { Translation } from "../types";
import type it from "../it/configurazione-registro-notifiche";

export default {
  "configurazione.audit.action.notification_rule.create": "Notice rule created",
  "configurazione.audit.action.notification_rule.update": "Notice rule changed",
  "configurazione.audit.action.notification_rule.delete": "Notice rule deleted",
} satisfies Translation<typeof it>;

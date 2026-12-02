import type { Translation } from "../types";
import type it from "../it/configurazione-calendari";

export default {
  "configurazione.audit.action.calendar.create": "Calendar created",
  "configurazione.audit.action.calendar.update": "Calendar changed",
  "configurazione.audit.action.calendar.delete": "Calendar deleted",
} satisfies Translation<typeof it>;

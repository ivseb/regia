import type { Translation } from "../types";
import type it from "../it/configurazione-registro-agenda";

export default {
  "configurazione.audit.action.governance.slot.publish": "Body windows published",
  "configurazione.audit.action.governance.slot.cancel": "Body window cancelled",
  "configurazione.audit.action.governance.slot.move": "Body window moved",
  "configurazione.audit.action.governance.booking.create": "Body window booked",
  "configurazione.audit.action.governance.booking.cancel": "Window booking cancelled",
  "configurazione.audit.action.governance.booking.promise": "Outcome date promised by the body",
  "configurazione.audit.action.governance.booking.deliver": "Body outcome delivered",
} satisfies Translation<typeof it>;

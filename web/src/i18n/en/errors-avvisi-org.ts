import type { Translation } from "../types";
import type it from "../it/errors-avvisi-org";

export default {
  "errors.validation.avvisi.event": "Choose when the notice should go out.",
  "errors.validation.avvisi.stage_required": "Choose the phase in which the notice should go out.",
  "errors.validation.avvisi.stage_unknown": "The process has no phase called “{stage}”: choose one of its phases.",
  "errors.validation.avvisi.no_recipients": "Choose at least one person, group, role or body to notify.",
  "errors.validation.avvisi.too_many": "Too many recipients: {max} at most. Use a group.",
  "errors.validation.avvisi.recipient_kind": "The recipient type isn't valid.",
  "errors.validation.avvisi.recipient_unknown": "One of the recipients no longer exists: choose another.",
} satisfies Translation<typeof it>;

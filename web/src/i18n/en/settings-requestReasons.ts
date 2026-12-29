// The reasons for a request, chosen by the organisation.
import type it from "../it/settings-requestReasons";
import type { Translation } from "../types";

export default {
  "settings.requestReasons.title": "Reasons for a request",
  "settings.requestReasons.intro":
    "The options offered to whoever opens a request. Use your organisation's own words. If you remove one, it stays on the requests that use it.",
  "settings.requestReasons.name": "Reason {n}",
  "settings.requestReasons.add": "Add a reason",
  "settings.requestReasons.gone": "Removed but still used by some requests:",
  "settings.requestReasons.back": "Put back “{name}”",
} satisfies Translation<typeof it>;

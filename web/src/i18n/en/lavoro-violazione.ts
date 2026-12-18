// Notice to the DPO about a possible personal data breach (usability review, G33).
import type { Translation } from "../types";
import type it from "../it/lavoro-violazione";

export default {
  "lavoro.notifications.risk.privacy_breach_possible":
    "<f>Possible personal data breach</f>: {key}, notify the supervisory authority by {due}",
} satisfies Translation<typeof it>;

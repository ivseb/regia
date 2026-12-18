// Traduzione inglese di it/crisis-incident.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/crisis-incident";

export default {
  "crisis.incident.gdpr": "GDPR · Notification to the data protection authority",
  "crisis.incident.gdprScaduta":
    "The 72-hour limit has passed: send the notification now, with the reasons for the delay.",
  "crisis.incident.gdprChi": "The DPO sends it: {dpos}.",
  "crisis.incident.gdprApri": "Open the DPO view",
} satisfies Translation<typeof it>;

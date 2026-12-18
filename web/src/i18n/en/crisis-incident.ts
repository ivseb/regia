// Traduzione inglese di it/crisis-incident.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/crisis-incident";

export default {
  "crisis.incident.gdpr": "GDPR · Notification to the data protection authority",
  "crisis.incident.gdprExpired":
    "The 72-hour limit has passed: send the notification now, with the reasons for the delay.",
  "crisis.incident.gdprWho": "The DPO sends it: {dpos}.",
  "crisis.incident.gdprOpen": "Open the DPO view",
} satisfies Translation<typeof it>;

// Traduzione inglese di it/notifications.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/notifications";

export default {
  "notifications.prefill": "Prefill from the template",
  "notifications.prefill_busy": "Preparing the draft…",
  "notifications.prefilled": {
    one: 'Draft prepared from the "{name}" template: {count} field still to write.',
    other: 'Draft prepared from the "{name}" template: {count} fields still to write.',
  },
  "notifications.recipient": "Recipient: {recipient}.",
  "notifications.check":
    'Check the fields marked "da verificare" and the references before sending: Regia does not send the notification.',

  "notifications.voluntary.title": "Voluntary notifications",
  "notifications.voluntary.intro":
    "No deadline: prepare them when a threat or an incident can help the authority or the CSIRT, even if the obligation does not apply.",
  "notifications.voluntary.dora_volontaria": "DORA · significant cyber threat (Art. 19(2))",
  "notifications.voluntary.nis2_volontaria": "NIS2 · voluntary notification (Art. 30)",
  "notifications.voluntary.create": "Prepare the voluntary notification",
  "notifications.voluntary.mandatory": "The incident must already be notified under this regime.",
  "notifications.voluntary.regime_inactive":
    "The DORA regime is not active: the DORA scheme is switched off in the configuration.",
  "notifications.voluntary.exists": "Already created: see above.",
  "notifications.voluntary.badge": "voluntary · no deadline",
} satisfies Translation<typeof it>;

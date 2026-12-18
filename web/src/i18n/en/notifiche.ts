import type { Translation } from "../types";
import type it from "../it/notifiche";

export default {
  // Notification templates
  "notifiche.prefill": "Prefill from the template",
  "notifiche.prefill_busy": "Preparing the draft…",
  "notifiche.prefilled": {
    one: 'Draft prepared from the "{name}" template: {count} field still to write.',
    other: 'Draft prepared from the "{name}" template: {count} fields still to write.',
  },
  "notifiche.recipient": "Recipient: {recipient}.",
  "notifiche.check":
    'Check the fields marked "da verificare" and the references before sending: Regia does not send the notification.',

  // Voluntary notifications
  "notifiche.voluntary.title": "Voluntary notifications",
  "notifiche.voluntary.intro":
    "No deadline: prepare them when a threat or an incident can help the authority or the CSIRT, even if the obligation does not apply.",
  "notifiche.voluntary.dora_volontaria": "DORA · significant cyber threat (Art. 19(2))",
  "notifiche.voluntary.nis2_volontaria": "NIS2 · voluntary notification (Art. 30)",
  "notifiche.voluntary.create": "Prepare the voluntary notification",
  "notifiche.voluntary.mandatory": "The incident must already be notified under this regime.",
  "notifiche.voluntary.regime_inactive":
    "The DORA regime is not active: the DORA scheme is switched off in the configuration.",
  "notifiche.voluntary.exists": "Already created: see above.",
  "notifiche.voluntary.badge": "voluntary · no deadline",
} satisfies Translation<typeof it>;

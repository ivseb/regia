// Traduzione inglese di it/settings-process-delegation.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-process-delegation";

export default {
  "settings.homeSetup.ingresso":
    "The steps to set up the organization, with what is missing and what does not add up. For new and already active organizations.",

  "settings.processDelegation.noDelegate.titolo": "You need the Processes delegation",
  "settings.processDelegation.noDelegate.testo":
    "Processes are seen and edited by whoever has the delegation for the Processes area, or for a single process. Ask {nomi}: it is assigned in Configuration → People → Owners.",
} satisfies Translation<typeof it>;

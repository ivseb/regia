// Traduzione inglese di it/continuity-bia-block.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/continuity-bia-block";

export default {
  "continuity.blocked": "BIA cannot be assessed yet. Map critical functions to capabilities first.",

  "continuity.block.capability": "Capabilities served and their BIA",
  "continuity.block.noCapability":
    "The application does not support any capability yet: without one, no BIA asks it for an RTO and RPO.",
  "continuity.block.collega": "Link the capabilities",
  "continuity.block.whoLinks": "Capabilities are linked by whoever looks after the architecture.",
  "continuity.block.senzaBia": "No BIA",
  "continuity.block.open": "Open",
  "continuity.block.start": "Start the BIA",
  "continuity.block.startAria": "Start the BIA of {name}",
  "continuity.block.whoStarts": 'The BIA is started by whoever has the "Business continuity manager" role.',

  "continuity.bia.holder": "Owner",
  "continuity.bia.noHolder": "nobody",
} satisfies Translation<typeof it>;

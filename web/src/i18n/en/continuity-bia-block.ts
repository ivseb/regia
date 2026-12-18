// Traduzione inglese di it/continuity-bia-block.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/continuity-bia-block";

export default {
  "continuity.blocked": "BIA cannot be assessed yet. Map critical functions to capabilities first.",

  "continuity.block.capability": "Capabilities served and their BIA",
  "continuity.block.nessunaCapability":
    "The application does not support any capability yet: without one, no BIA asks it for an RTO and RPO.",
  "continuity.block.collega": "Link the capabilities",
  "continuity.block.senzaBia": "No BIA",
  "continuity.block.apri": "Open",
  "continuity.block.avvia": "Start the BIA",
  "continuity.block.avviaAria": "Start the BIA of {name}",
  "continuity.block.chiAvvia": 'The BIA is started by whoever has the "Business continuity manager" role.',

  "continuity.bia.titolare": "Owner",
  "continuity.bia.nessunTitolare": "nobody",
} satisfies Translation<typeof it>;

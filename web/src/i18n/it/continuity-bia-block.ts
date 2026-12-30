// Testi dei gruppi di chiavi «continuity.blocked.», «continuity.block.», «continuity.bia.».
import type { Source } from "../types";

export default {
  "continuity.blocked": "BIA non valutabile. Collega prima le funzioni critiche alle capability.",

  // 9. Continuità nella scheda dell'applicazione
  "continuity.block.capability": "Capability servite e la loro BIA",
  "continuity.block.noCapability":
    "L'applicazione non supporta ancora nessuna capability: senza, nessuna BIA le chiede RTO e RPO.",
  "continuity.block.collega": "Collega le capability",
  "continuity.block.whoLinks": "Le capability le collega chi cura l'architettura.",
  "continuity.block.senzaBia": "Nessuna BIA",
  "continuity.block.open": "Apri",
  "continuity.block.start": "Avvia la BIA",
  "continuity.block.startAria": "Avvia la BIA di {name}",
  "continuity.block.whoStarts": "La BIA la avvia chi ha il ruolo «Responsabile della continuità».",

  // 10. Titolare della BIA
  "continuity.bia.holder": "Titolare",
  "continuity.bia.noHolder": "nessuno",
} satisfies Source;

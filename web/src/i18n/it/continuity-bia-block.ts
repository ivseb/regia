// Testi dei gruppi di chiavi «continuity.blocked.», «continuity.block.», «continuity.bia.».
import type { Source } from "../types";

export default {
  "continuity.blocked": "BIA non valutabile. Collega prima le funzioni critiche alle capability.",

  // 9. Continuità nella scheda dell'applicazione
  "continuity.block.capability": "Capability servite e la loro BIA",
  "continuity.block.nessunaCapability":
    "L'applicazione non supporta ancora nessuna capability: senza, nessuna BIA le chiede RTO e RPO.",
  "continuity.block.collega": "Collega le capability",
  "continuity.block.senzaBia": "Nessuna BIA",
  "continuity.block.apri": "Apri",
  "continuity.block.avvia": "Avvia la BIA",
  "continuity.block.avviaAria": "Avvia la BIA di {name}",
  "continuity.block.chiAvvia": "La BIA la avvia chi ha il ruolo «Responsabile della continuità».",

  // 10. Titolare della BIA
  "continuity.bia.titolare": "Titolare",
  "continuity.bia.nessunTitolare": "nessuno",
} satisfies Source;

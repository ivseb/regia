// Traduzione inglese di it/governance-archived-services.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/governance-archived-services";

export default {
  "governance.servizi.archivia": "Archive",
  "governance.servizi.archivia_conferma": "Archive the service",
  "governance.servizi.archivia_aiuto":
    "The service disappears from lists and counts, its history stays. If the pipeline keeps sending data, the data is recorded and the service stays archived.",
  "governance.servizi.nota": "Note (optional)",
  "governance.servizi.nota_di": "Note for archiving {name}",
  "governance.servizi.ripristina": "Restore",
  "governance.servizi.gruppo": "Archived services ({n})",
  "governance.servizi.gruppo_aiuto":
    "They no longer appear in lists. Restore them from here, even if the pipeline keeps sending data. Services archived because an inventory no longer declares them come back on their own when they reappear in the list.",
  "governance.servizi.archiviato_il": "Archived on {date}",
  "governance.servizi.ultimo_invio": "Last pipeline submission: {date}",
  "governance.servizi.ancora_attivo": "The pipeline is still sending data.",
  "governance.servizi.nessun_invio": "No submission received.",
  "governance.servizi.nota_scritta": "Note: {note}",
} satisfies Translation<typeof it>;

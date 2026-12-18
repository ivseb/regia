// Traduzione inglese di it/governance-archived-services.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/governance-archived-services";

export default {
  "governance.servizi.archive": "Archive",
  "governance.servizi.archive_confirm": "Archive the service",
  "governance.servizi.archive_help":
    "The service disappears from lists and counts, its history stays. If the pipeline keeps sending data, the data is recorded and the service stays archived.",
  "governance.servizi.nota": "Note (optional)",
  "governance.servizi.note_of": "Note for archiving {name}",
  "governance.servizi.ripristina": "Restore",
  "governance.servizi.gruppo": "Archived services ({n})",
  "governance.servizi.group_help":
    "They no longer appear in lists. Restore them from here, even if the pipeline keeps sending data. Services archived because an inventory no longer declares them come back on their own when they reappear in the list.",
  "governance.servizi.archived_on": "Archived on {date}",
  "governance.servizi.last_send": "Last pipeline submission: {date}",
  "governance.servizi.still_active": "The pipeline is still sending data.",
  "governance.servizi.no_dispatch": "No submission received.",
  "governance.servizi.written_note": "Note: {note}",
} satisfies Translation<typeof it>;

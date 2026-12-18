// Servizi archiviati nella configurazione DevSecOps (area «governance»).
import type { Source } from "../types";

export default {
  "governance.servizi.archive": "Archivia",
  "governance.servizi.archive_confirm": "Archivia il servizio",
  "governance.servizi.archive_help":
    "Il servizio sparisce dagli elenchi e dai conteggi, lo storico resta. Se la pipeline continua a inviare dati, i dati si registrano e il servizio resta archiviato.",
  "governance.servizi.nota": "Nota (facoltativa)",
  "governance.servizi.note_of": "Nota per l'archiviazione di {name}",
  "governance.servizi.ripristina": "Ripristina",
  "governance.servizi.gruppo": "Servizi archiviati ({n})",
  "governance.servizi.group_help":
    "Non compaiono più negli elenchi. Si ripristinano da qui, anche se la pipeline continua a inviare dati. Quelli archiviati perché non più dichiarati in un inventario tornano da soli se ricompaiono nell'elenco.",
  "governance.servizi.archived_on": "Archiviato il {date}",
  "governance.servizi.last_send": "Ultimo invio della pipeline: {date}",
  "governance.servizi.still_active": "La pipeline sta ancora inviando dati.",
  "governance.servizi.no_dispatch": "Nessun invio ricevuto.",
  "governance.servizi.written_note": "Nota: {note}",
} satisfies Source;

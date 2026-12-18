// Servizi archiviati nella configurazione DevSecOps (area «governance»).
import type { Source } from "../types";

export default {
  "governance.servizi.archivia": "Archivia",
  "governance.servizi.archivia_conferma": "Archivia il servizio",
  "governance.servizi.archivia_aiuto":
    "Il servizio sparisce dagli elenchi e dai conteggi, lo storico resta. Se la pipeline continua a inviare dati, i dati si registrano e il servizio resta archiviato.",
  "governance.servizi.nota": "Nota (facoltativa)",
  "governance.servizi.nota_di": "Nota per l'archiviazione di {name}",
  "governance.servizi.ripristina": "Ripristina",
  "governance.servizi.gruppo": "Servizi archiviati ({n})",
  "governance.servizi.gruppo_aiuto":
    "Non compaiono più negli elenchi. Si ripristinano da qui, anche se la pipeline continua a inviare dati. Quelli archiviati perché non più dichiarati in un inventario tornano da soli se ricompaiono nell'elenco.",
  "governance.servizi.archiviato_il": "Archiviato il {date}",
  "governance.servizi.ultimo_invio": "Ultimo invio della pipeline: {date}",
  "governance.servizi.ancora_attivo": "La pipeline sta ancora inviando dati.",
  "governance.servizi.nessun_invio": "Nessun invio ricevuto.",
  "governance.servizi.nota_scritta": "Nota: {note}",
} satisfies Source;

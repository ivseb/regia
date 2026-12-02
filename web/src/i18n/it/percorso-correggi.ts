// «Correggi la fase» nel percorso della richiesta (web/src/pages/CorreggiFase.tsx).
import type { Source } from "../types";

export default {
  "percorso.correggi.title": "Correggi la fase",
  "percorso.correggi.intro": "La richiesta è in «{phase}». Se ci è finita per errore, puoi riportarla in una fase che ha già attraversato. Si torna solo indietro, così nessun controllo viene saltato.",
  "percorso.correggi.teaser": "È in «{phase}» per errore?",
  "percorso.correggi.open": "Correggi la fase…",
  "percorso.correggi.where": "In quale fase torna?",
  "percorso.correggi.reason": "Perché la correggi?",
  "percorso.correggi.reasonHelp": "Obbligatorio: resta nella storia della richiesta e nel registro delle attività.",
  "percorso.correggi.preview": "Che cosa succede",
  "percorso.correggi.p.moves": "{key} torna in «{to}».",
  "percorso.correggi.p.requester": "Il richiedente, {name}, riceve un avviso, come chi segue la richiesta.",
  "percorso.correggi.p.followers": "Chi segue la richiesta riceve un avviso.",
  "percorso.correggi.p.approvals": {"one": "L'approvazione in attesa si chiude.", "other": "Le {count} approvazioni in attesa si chiudono."},
  "percorso.correggi.p.noRules": "Non scattano le regole di ingresso in «{to}» e il processo non cambia: nessuna versione nuova.",
  "percorso.correggi.p.history": "Nella storia resta: corretta da {name}, motivo «{reason}».",
  "percorso.correggi.p.reasonMissing": "…",
  "percorso.correggi.confirm": "Riporta in «{to}»",
  "percorso.correggi.cancel": "Annulla",
  "percorso.correggi.done": "Fatto: la richiesta è tornata in «{to}».",
} satisfies Source;

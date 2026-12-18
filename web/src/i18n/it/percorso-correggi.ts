// «Correggi la fase» per ogni elemento con processo (web/src/pages/FixRequestStage.tsx).
import type { Source } from "../types";

export default {
  "percorso.correggi.title": "Correggi la fase",
  "percorso.correggi.intro":
    "«{phase}» è un errore? Puoi riportare {key} in una fase che ha già attraversato. Si torna solo indietro, così nessun controllo viene saltato.",
  "percorso.correggi.teaser": "È in «{phase}» per errore?",
  "percorso.correggi.open": "Correggi la fase…",
  "percorso.correggi.where": "In quale fase torna?",
  "percorso.correggi.reason": "Perché la correggi?",
  "percorso.correggi.reasonHelp": "Obbligatorio: resta nella storia e nel registro delle attività.",
  "percorso.correggi.preview": "Che cosa succede",
  "percorso.correggi.p.moves": "{key} torna in «{to}».",
  "percorso.correggi.p.requester": "Il richiedente, {name}, riceve un avviso, come chi segue la richiesta.",
  "percorso.correggi.p.followers": "Chi segue {key} riceve un avviso.",
  "percorso.correggi.introOpen":
    "Il passaggio a «{phase}» è stato un errore, per esempio un avvio fatto troppo presto? Puoi riportare {key} in una fase che ha già attraversato. Si torna solo indietro, così nessun controllo viene saltato.",
  "percorso.correggi.introLock":
    "Per cambiare un dato bloccato in «{phase}» riporti {key} in «{to}»: lì il dato si modifica, e poi la richiesta ripassa dalle fasi successive e torna a farsi approvare. Non serve che il passaggio sia stato un errore.",
  "percorso.correggi.introLockOther":
    "Per cambiare un dato bloccato in «{phase}» riporti {key} in «{to}»: lì il dato si modifica, e poi {key} ripassa dalle fasi successive, approvazioni comprese. Non serve che il passaggio sia stato un errore.",
  "percorso.correggi.reasonLock": "Che cosa cambi e perché?",
  "percorso.correggi.p.workStays": "Il lavoro fatto nel frattempo resta: cambia solo la fase.",
  "percorso.correggi.p.author": "{name}, che ha creato {key}, riceve un avviso, come chi segue {key}.",
  "percorso.correggi.p.approvals": {
    one: "L'approvazione in attesa si chiude.",
    other: "Le {count} approvazioni in attesa si chiudono.",
  },
  "percorso.correggi.p.noRules":
    "Non scattano le regole di ingresso in «{to}» e il processo non cambia: nessuna versione nuova.",
  "percorso.correggi.p.history": "Nella storia resta: corretta da {name}, motivo «{reason}».",
  "percorso.correggi.p.reasonMissing": "…",
  "percorso.correggi.confirm": "Riporta in «{to}»",
  "percorso.correggi.cancel": "Annulla",
  "percorso.correggi.done": "Fatto: {key} ora è in «{to}».",
} satisfies Source;

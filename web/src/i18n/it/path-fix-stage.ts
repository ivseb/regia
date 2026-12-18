// «Correggi la fase» per ogni elemento con processo (web/src/pages/FixRequestStage.tsx).
import type { Source } from "../types";

export default {
  "path.correggi.title": "Correggi la fase",
  "path.correggi.intro":
    "«{phase}» è un errore? Puoi riportare {key} in una fase che ha già attraversato. Si torna solo indietro, così nessun controllo viene saltato.",
  "path.correggi.teaser": "È in «{phase}» per errore?",
  "path.correggi.open": "Correggi la fase…",
  "path.correggi.where": "In quale fase torna?",
  "path.correggi.reason": "Perché la correggi?",
  "path.correggi.reasonHelp": "Obbligatorio: resta nella storia e nel registro delle attività.",
  "path.correggi.preview": "Che cosa succede",
  "path.correggi.p.moves": "{key} torna in «{to}».",
  "path.correggi.p.requester": "Il richiedente, {name}, riceve un avviso, come chi segue la richiesta.",
  "path.correggi.p.followers": "Chi segue {key} riceve un avviso.",
  "path.correggi.introOpen":
    "Il passaggio a «{phase}» è stato un errore, per esempio un avvio fatto troppo presto? Puoi riportare {key} in una fase che ha già attraversato. Si torna solo indietro, così nessun controllo viene saltato.",
  "path.correggi.introLock":
    "Per cambiare un dato bloccato in «{phase}» riporti {key} in «{to}»: lì il dato si modifica, e poi la richiesta ripassa dalle fasi successive e torna a farsi approvare. Non serve che il passaggio sia stato un errore.",
  "path.correggi.introLockOther":
    "Per cambiare un dato bloccato in «{phase}» riporti {key} in «{to}»: lì il dato si modifica, e poi {key} ripassa dalle fasi successive, approvazioni comprese. Non serve che il passaggio sia stato un errore.",
  "path.correggi.reasonLock": "Che cosa cambi e perché?",
  "path.correggi.p.workStays": "Il lavoro fatto nel frattempo resta: cambia solo la fase.",
  "path.correggi.p.author": "{name}, che ha creato {key}, riceve un avviso, come chi segue {key}.",
  "path.correggi.p.approvals": {
    one: "L'approvazione in attesa si chiude.",
    other: "Le {count} approvazioni in attesa si chiudono.",
  },
  "path.correggi.p.noRules":
    "Non scattano le regole di ingresso in «{to}» e il processo non cambia: nessuna versione nuova.",
  "path.correggi.p.history": "Nella storia resta: corretta da {name}, motivo «{reason}».",
  "path.correggi.p.reasonMissing": "…",
  "path.correggi.confirm": "Riporta in «{to}»",
  "path.correggi.cancel": "Annulla",
  "path.correggi.done": "Fatto: {key} ora è in «{to}».",
} satisfies Source;

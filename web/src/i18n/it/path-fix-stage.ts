// «Correggi la fase» per ogni elemento con processo (web/src/pages/demand/FixRequestStage.tsx).
import type { Source } from "../types";

export default {
  "path.fix.title": "Correggi la fase",
  "path.fix.intro":
    "«{phase}» è un errore? Puoi riportare {key} in una fase che ha già attraversato. Si torna solo indietro, così nessun controllo viene saltato.",
  "path.fix.teaser": "È in «{phase}» per errore?",
  "path.fix.open": "Correggi la fase…",
  "path.fix.where": "In quale fase torna?",
  "path.fix.reason": "Perché la correggi?",
  "path.fix.reasonHelp": "Obbligatorio: resta nella storia e nel registro delle attività.",
  "path.fix.preview": "Che cosa succede",
  "path.fix.p.moves": "{key} torna in «{to}».",
  "path.fix.p.requester": "Il richiedente, {name}, riceve un avviso, come chi segue la richiesta.",
  "path.fix.p.followers": "Chi segue {key} riceve un avviso.",
  "path.fix.introOpen":
    "Il passaggio a «{phase}» è stato un errore, per esempio un avvio fatto troppo presto? Puoi riportare {key} in una fase che ha già attraversato. Si torna solo indietro, così nessun controllo viene saltato.",
  "path.fix.introLock":
    "Per cambiare un dato bloccato in «{phase}» riporti {key} in «{to}»: lì il dato si modifica, e poi la richiesta ripassa dalle fasi successive e torna a farsi approvare. Non serve che il passaggio sia stato un errore.",
  "path.fix.introLockOther":
    "Per cambiare un dato bloccato in «{phase}» riporti {key} in «{to}»: lì il dato si modifica, e poi {key} ripassa dalle fasi successive, approvazioni comprese. Non serve che il passaggio sia stato un errore.",
  "path.fix.reasonLock": "Che cosa cambi e perché?",
  "path.fix.p.workStays": "Il lavoro fatto nel frattempo resta: cambia solo la fase.",
  "path.fix.p.author": "{name}, che ha creato {key}, riceve un avviso, come chi segue {key}.",
  "path.fix.p.approvals": {
    one: "L'approvazione in attesa si chiude.",
    other: "Le {count} approvazioni in attesa si chiudono.",
  },
  "path.fix.p.noRules":
    "Non scattano le regole di ingresso in «{to}» e il processo non cambia: nessuna versione nuova.",
  "path.fix.p.history": "Nella storia resta: corretta da {name}, motivo «{reason}».",
  "path.fix.p.reasonMissing": "…",
  "path.fix.confirm": "Riporta in «{to}»",
  "path.fix.cancel": "Annulla",
  "path.fix.done": "Fatto: {key} ora è in «{to}».",
} satisfies Source;

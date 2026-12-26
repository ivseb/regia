// Impatti proposti dall'AI per una richiesta (funzione «impacts»).
// Le chiavi iniziano con «ai.»: vedi docs/development/texts-and-languages.md.
import type { Source } from "../types";

export default {
  "ai.feature.impacts": "Impatti dalla richiesta",
  "ai.feature.impacts.d":
    "Applicazioni impattate proposte da testo della richiesta, asset citati, catalogo con le capability e impatti delle richieste simili, con motivo, confidenza e fonte.",
  "ai.feature.impacts_backtest": "Prova degli impatti sulle richieste passate",
  "ai.impacts.title": "Impatti proposti dall'AI",
  "ai.impacts.propose": "Proponi gli impatti",
  "ai.impacts.again": "Proponi di nuovo",
  "ai.impacts.help":
    "L'AI legge la richiesta, gli asset citati, il catalogo delle applicazioni con le capability e gli impatti delle richieste simili, e propone fino a otto applicazioni impattate. Niente si crea finché non scegli.",
  "ai.impacts.working": "Sto leggendo la richiesta e il catalogo…",
  "ai.impacts.result": "{n} applicazioni proposte: spunta quelle da impattare; il tipo di intervento si può cambiare.",
  "ai.impacts.nothing": "Nessuna applicazione nuova da proporre.",
  "ai.impacts.read": "Letti: {assets} asset citati, {catalog} applicazioni del catalogo, {similar} richieste simili.",
  "ai.impacts.skipped": "{n} scartate da Regia (inesistenti, già impattate o con le sole dipendenze come motivo).",
  "ai.impacts.noTeam": "senza team",
  "ai.impacts.sources": "Fonti:",
  "ai.impacts.source.text": "testo della richiesta",
  "ai.impacts.source.asset": "asset citato",
  "ai.impacts.source.catalog": "catalogo",
  "ai.impacts.source.similar": "richieste simili",
  "ai.impacts.source.dependencies": "dipendenze",
  "ai.impacts.source.discovery": "ricerca nel codice fatta in Discovery",
  "ai.impacts.confidence.high": "confidenza alta",
  "ai.impacts.confidence.medium": "confidenza media",
  "ai.impacts.confidence.low": "confidenza bassa",
  "ai.impacts.kind": "Tipo di intervento su {app}",
  "ai.impacts.create": "Crea gli impatti selezionati ({n})",
  "ai.impacts.discard": "Scarta",
  "ai.impacts.note":
    "Gli impatti nascono come quelli aperti a mano: team owner dell'applicazione, fase iniziale, stima da fare.",
  "ai.impacts.created": "Creati {n} impatti:",
  "ai.impacts.discarded": "{n} proposte scartate.",
  "ai.impacts.failed": "Impatto su {app} non creato: {error}",
} satisfies Source;

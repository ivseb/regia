// Impatti proposti dall'AI per una richiesta (funzione «impatti»).
// Le chiavi iniziano con «ai.»: vedi docs/sviluppo/testi-e-lingue.md.
import type { Source } from "../types";

export default {
  "ai.feature.impatti": "Impatti dalla richiesta",
  "ai.feature.impatti.d":
    "Applicazioni impattate proposte da testo della richiesta, asset citati, catalogo con le capability e impatti delle richieste simili, con motivo, confidenza e fonte.",
  "ai.feature.impatti_prova": "Prova degli impatti sulle richieste passate",
  "ai.impatti.title": "Impatti proposti dall'AI",
  "ai.impatti.propose": "Proponi gli impatti",
  "ai.impatti.again": "Proponi di nuovo",
  "ai.impatti.help":
    "L'AI legge la richiesta, gli asset citati, il catalogo delle applicazioni con le capability e gli impatti delle richieste simili, e propone fino a otto applicazioni impattate. Niente si crea finché non scegli.",
  "ai.impatti.working": "Sto leggendo la richiesta e il catalogo…",
  "ai.impatti.result": "{n} applicazioni proposte: spunta quelle da impattare; il tipo di intervento si può cambiare.",
  "ai.impatti.nothing": "Nessuna applicazione nuova da proporre.",
  "ai.impatti.read": "Letti: {assets} asset citati, {catalog} applicazioni del catalogo, {similar} richieste simili.",
  "ai.impatti.skipped": "{n} scartate da Regia (inesistenti, già impattate o con le sole dipendenze come motivo).",
  "ai.impatti.noTeam": "senza team",
  "ai.impatti.sources": "Fonti:",
  "ai.impatti.source.testo": "testo della richiesta",
  "ai.impatti.source.asset": "asset citato",
  "ai.impatti.source.catalogo": "catalogo",
  "ai.impatti.source.simili": "richieste simili",
  "ai.impatti.source.dipendenze": "dipendenze",
  "ai.impatti.confidence.alta": "confidenza alta",
  "ai.impatti.confidence.media": "confidenza media",
  "ai.impatti.confidence.bassa": "confidenza bassa",
  "ai.impatti.kind": "Tipo di intervento su {app}",
  "ai.impatti.create": "Crea gli impatti selezionati ({n})",
  "ai.impatti.discard": "Scarta",
  "ai.impatti.note":
    "Gli impatti nascono come quelli aperti a mano: team owner dell'applicazione, fase iniziale, stima da fare.",
  "ai.impatti.created": "Creati {n} impatti:",
  "ai.impatti.discarded": "{n} proposte scartate.",
  "ai.impatti.failed": "Impatto su {app} non creato: {error}",
} satisfies Source;

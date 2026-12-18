// Casi di test proposti dall'AI per una story (funzione «casi_test»).
// Le chiavi iniziano con «ai.»: vedi docs/sviluppo/testi-e-lingue.md.
import type { Source } from "../types";

export default {
  "ai.feature.casi_test": "Casi di test dalla story",
  "ai.feature.casi_test.d":
    "Casi di test proposti da story, criteri di accettazione, requisiti e bug collegati, senza doppioni dei casi esistenti.",
  "ai.casiTest.title": "Casi proposti dall'AI",
  "ai.casiTest.propose": "Proponi casi di test",
  "ai.casiTest.again": "Proponi di nuovo",
  "ai.casiTest.help":
    "L'AI legge la story, i criteri di accettazione, i requisiti e i bug collegati e i casi che già la verificano, e propone fino a sei casi nuovi. Niente si crea finché non scegli.",
  "ai.casiTest.working": "Sto leggendo la story e preparando i casi…",
  "ai.casiTest.result":
    "{n} casi proposti: spunta quelli da creare; titolo, precondizioni e passi si possono cambiare.",
  "ai.casiTest.nothing": "Nessun caso nuovo da proporre.",
  "ai.casiTest.skipped": "{n} scartati da Regia (doppioni dei casi esistenti o senza passi).",
  "ai.casiTest.pick": "Scegli «{title}»",
  "ai.casiTest.edit": "Modifica",
  "ai.casiTest.editDone": "Fatto",
  "ai.casiTest.titleLabel": "Titolo del caso",
  "ai.casiTest.preconditions": "Precondizioni:",
  "ai.casiTest.data": "dati: {data}",
  "ai.casiTest.confidence.alta": "confidenza alta",
  "ai.casiTest.confidence.media": "confidenza media",
  "ai.casiTest.confidence.bassa": "confidenza bassa",
  "ai.casiTest.create": "Crea i casi selezionati ({n})",
  "ai.casiTest.discard": "Scarta",
  "ai.casiTest.note":
    "I casi nascono nello spazio della story, in Bozza, con i passi e la relazione «verifica»; si rileggono e si completano dal piano dei test.",
  "ai.casiTest.created": "Creati {n} casi:",
  "ai.casiTest.discarded": "{n} proposte scartate.",
  "ai.casiTest.failed": "«{title}» non creato: {error}",
} satisfies Source;

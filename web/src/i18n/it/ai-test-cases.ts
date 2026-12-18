// Casi di test proposti dall'AI per una story (funzione «test_cases»).
// Le chiavi iniziano con «ai.»: vedi docs/development/texts-and-languages.md.
import type { Source } from "../types";

export default {
  "ai.feature.test_cases": "Casi di test dalla story",
  "ai.feature.test_cases.d":
    "Casi di test proposti da story, criteri di accettazione, requisiti e bug collegati, senza doppioni dei casi esistenti.",
  "ai.testCases.title": "Casi proposti dall'AI",
  "ai.testCases.propose": "Proponi casi di test",
  "ai.testCases.again": "Proponi di nuovo",
  "ai.testCases.help":
    "L'AI legge la story, i criteri di accettazione, i requisiti e i bug collegati e i casi che già la verificano, e propone fino a sei casi nuovi. Niente si crea finché non scegli.",
  "ai.testCases.working": "Sto leggendo la story e preparando i casi…",
  "ai.testCases.result":
    "{n} casi proposti: spunta quelli da creare; titolo, precondizioni e passi si possono cambiare.",
  "ai.testCases.nothing": "Nessun caso nuovo da proporre.",
  "ai.testCases.skipped": "{n} scartati da Regia (doppioni dei casi esistenti o senza passi).",
  "ai.testCases.pick": "Scegli «{title}»",
  "ai.testCases.edit": "Modifica",
  "ai.testCases.editDone": "Fatto",
  "ai.testCases.titleLabel": "Titolo del caso",
  "ai.testCases.preconditions": "Precondizioni:",
  "ai.testCases.data": "dati: {data}",
  "ai.testCases.confidence.high": "confidenza alta",
  "ai.testCases.confidence.medium": "confidenza media",
  "ai.testCases.confidence.low": "confidenza bassa",
  "ai.testCases.create": "Crea i casi selezionati ({n})",
  "ai.testCases.discard": "Scarta",
  "ai.testCases.note":
    "I casi nascono nello spazio della story, in Bozza, con i passi e la relazione «verifica»; si rileggono e si completano dal piano dei test.",
  "ai.testCases.created": "Creati {n} casi:",
  "ai.testCases.discarded": "{n} proposte scartate.",
  "ai.testCases.failed": "«{title}» non creato: {error}",
} satisfies Source;

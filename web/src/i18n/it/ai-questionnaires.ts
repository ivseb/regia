// Questionari precompilati dall'AI (funzione «questionnaires»).
// Le chiavi iniziano con «ai.»: vedi docs/development/texts-and-languages.md.
import type { Source } from "../types";

export default {
  "ai.feature.questionnaires": "Questionari precompilati",
  "ai.feature.questionnaires.d":
    "Risposte proposte per le domande di una sezione, ognuna con la sua fonte: valutazioni concluse, fatti del grafo, pagine Knowledge, allegati.",
  "ai.questionnaires.propose": "Proponi le risposte",
  "ai.questionnaires.proposeHelp":
    "L'AI legge le valutazioni concluse della stessa applicazione (e di quelle simili), i fatti del grafo, le pagine collegate e gli allegati, e propone una risposta per le domande ancora vuote. Niente si salva finché non lo accetti.",
  "ai.questionnaires.working": "Sto leggendo le fonti e preparando le proposte…",
  "ai.questionnaires.result": "{proposed} proposte con fonte, {none} da compilare a mano.",
  "ai.questionnaires.remaining": "Restano {n} domande: chiedi di nuovo per proporle.",
  "ai.questionnaires.acceptSection": "Accetta le proposte della sezione ({n})",
  "ai.questionnaires.confirmTitle":
    "Queste domande cambiano il punteggio o generano prescrizioni e requisiti. Rileggile prima di accettarle tutte:",
  "ai.questionnaires.confirmAll": "Accetta tutte",
  "ai.questionnaires.cancel": "Annulla",
  "ai.questionnaires.boxLabel": "Proposta dell'AI",
  "ai.questionnaires.accept": "Accetta",
  "ai.questionnaires.edit": "Modifica",
  "ai.questionnaires.acceptEdited": "Accetta con la modifica",
  "ai.questionnaires.discard": "Scarta",
  "ai.questionnaires.none": "Nessuna fonte: da compilare a mano.",
  "ai.questionnaires.confidence.high": "confidenza alta",
  "ai.questionnaires.confidence.medium": "confidenza media",
  "ai.questionnaires.confidence.low": "confidenza bassa",
  "ai.questionnaires.sources": "Fonti:",
  "ai.questionnaires.source.answer": "risposta confermata in {key}",
  "ai.questionnaires.source.similar": "risposta di {app} (applicazione simile) in {key}",
  "ai.questionnaires.source.page": "pagina {key} «{title}»",
  "ai.questionnaires.source.fact": "{key}: {detail}",
  "ai.questionnaires.source.attachment": "allegato «{name}» di {key}",
  "ai.questionnaires.careful": "Guardala con attenzione prima di accettarla.",
} satisfies Source;

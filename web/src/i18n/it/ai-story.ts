// Story proposte dall'AI per un epic (funzione «stories»).
// Le chiavi iniziano con «ai.»: vedi docs/development/texts-and-languages.md.
import type { Source } from "../types";

export default {
  "ai.feature.stories": "Story dall'epic",
  "ai.feature.stories.d":
    "Story con criteri di accettazione e stima indicativa proposte da epic, richiesta o progetto d'origine, applicazioni coinvolte e story esistenti, senza doppioni.",
  "ai.story.title": "Story proposte dall'AI",
  "ai.story.propose": "Proponi le story",
  "ai.story.again": "Proponi di nuovo",
  "ai.story.help":
    "L'AI legge l'epic, da dove nasce (impatto e richiesta o work package e progetto), le applicazioni coinvolte e le story che ha già, e propone fino a dieci story nuove con i criteri di accettazione. Niente si crea finché non scegli.",
  "ai.story.working": "Sto leggendo l'epic e preparando le story…",
  "ai.story.result":
    "{n} story proposte: spunta quelle da creare; titolo, criteri, descrizione e punti si possono cambiare.",
  "ai.story.nothing": "Nessuna story nuova da proporre.",
  "ai.story.read": "Letti: {existing} story esistenti, {applications} applicazioni, origine: {origin}.",
  "ai.story.skipped": "{n} scartate da Regia (simili a story esistenti o ad altre proposte, oppure senza criteri).",
  "ai.story.pick": "Scegli la story «{title}»",
  "ai.story.titleLabel": "Titolo della story",
  "ai.story.confidence.high": "confidenza alta",
  "ai.story.confidence.medium": "confidenza media",
  "ai.story.confidence.low": "confidenza bassa",
  "ai.story.points": "{n} punti",
  "ai.story.pointsLabel": "Punti (stima indicativa)",
  "ai.story.criteria": "Criteri di accettazione",
  "ai.story.criteriaHelp": "Markdown: un criterio per riga, con il trattino.",
  "ai.story.description": "Descrizione",
  "ai.story.edit": "Modifica",
  "ai.story.editDone": "Fatto",
  "ai.story.create": "Crea le story selezionate ({n})",
  "ai.story.discard": "Scarta",
  "ai.story.note":
    "Le story nascono sotto l'epic, nel suo spazio, in fondo al backlog, con i criteri nel campo «Criteri di accettazione».",
  "ai.story.noteNoField":
    "Le story nascono sotto l'epic, nel suo spazio, in fondo al backlog; la story non ha il campo dei criteri, quindi finiscono nella descrizione.",
  "ai.story.created": "Create {n} story:",
  "ai.story.discarded": "{n} proposte scartate.",
  "ai.story.failed": "Story «{title}» non creata: {error}",
} satisfies Source;

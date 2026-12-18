// AI: assistente nella scheda e alla creazione.
// Le chiavi iniziano con «ai.»: vedi docs/development/texts-and-languages.md.
import type { Source } from "../types";

export default {
  "ai.feature.gaps": "Cosa manca per decidere",
  "ai.feature.gaps.d":
    "Campi vuoti o incoerenti, relazioni attese e domande aperte nei commenti, sulla scheda di un elemento.",

  "ai.card.title": "Assistente",
  "ai.card.note": "Legge solo ciò che vedi. Rileggi sempre: nulla si scrive senza di te.",
  "ai.card.noteMasked": "Legge solo ciò che vedi, con i dati personali mascherati. Nulla si scrive senza di te.",
  "ai.card.summary": "Riassumi",
  "ai.card.gaps": "Cosa manca per decidere",
  "ai.card.draft": "Scrivi una bozza",
  "ai.card.draftKind": "Bozza di",
  "ai.card.kindDraft.comment": "Commento",
  "ai.card.kindDraft.reply": "Risposta al richiedente",
  "ai.card.kindDraft.description": "Descrizione",
  "ai.card.hint": "Indicazioni (facoltative)",
  "ai.card.hintPh": "Per esempio: chiedi il budget previsto",
  "ai.card.write": "Scrivi la bozza",
  "ai.card.working": "L'assistente sta leggendo…",
  "ai.card.summaryTitle": "Riassunto",
  "ai.card.gapsTitle": "Cosa manca per decidere",
  "ai.card.gaps.none": "Non manca niente di evidente: i campi obbligatori ci sono e non ci sono domande aperte.",
  "ai.card.gaps.list": "Cose che mancano o non tornano",
  "ai.card.kind.field": "Campo",
  "ai.card.kind.description": "Descrizione",
  "ai.card.kind.relation": "Collegamento",
  "ai.card.kind.question": "Domanda aperta",
  "ai.card.kind.inconsistency": "Da verificare",
  "ai.card.gap.toComment": "Vai al commento di {who}",
  "ai.card.gap.toDescription": "Vai alla descrizione",
  "ai.card.gap.toField": "Vai a «{name}»",
  "ai.card.gap.byRegia": "controllo di Regia",
  "ai.card.unverified": {
    one: "Una voce citava un campo, un commento o un elemento che non esiste: è rimasta senza link.",
    other: "{count} voci citavano campi, commenti o elementi che non esistono: sono rimaste senza link.",
  },
  "ai.card.draftLabel.comment": "Bozza del commento",
  "ai.card.draftLabel.reply": "Bozza della risposta al richiedente",
  "ai.card.draftLabel.description": "Bozza della nuova descrizione",
  "ai.card.draftReview":
    "Rileggila e cambiala come vuoi: si inserisce solo quando premi il pulsante, con i tuoi permessi.",
  "ai.card.insert.comment": "Pubblica come commento",
  "ai.card.insert.description": "Sostituisci la descrizione",
  "ai.card.inserted.comment": "Commento pubblicato.",
  "ai.card.inserted.description": "Descrizione aggiornata.",
  "ai.card.discard": "Scarta",

  "ai.triage.title": "Assistente",
  "ai.triage.run": "Cerca duplicati e proponi i campi",
  "ai.triage.help":
    "Cerca richieste simili che potrebbero essere la stessa e propone i valori dei campi: accetti tu, uno per uno.",
  "ai.triage.none": {
    one: "Nessun duplicato probabile (un elemento simile esaminato) e nessuna proposta.",
    other: "Nessun duplicato probabile ({count} elementi simili esaminati) e nessuna proposta.",
  },
  "ai.triage.duplicates": "Forse esiste già",
  "ai.triage.fields": "Valori proposti",
  "ai.triage.accept": "Accetta",
  "ai.triage.acceptField": "Accetta {name}: {value}",
  "ai.triage.accepted": "Accettato",
  "ai.triage.links": "Asset che potrebbe riguardare",
  "ai.triage.linksHelp": "Quelli spuntati si citano nella richiesta dopo il salvataggio.",
} satisfies Source;

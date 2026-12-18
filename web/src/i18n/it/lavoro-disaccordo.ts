// Disaccordo sull'esito di una valutazione: sale al livello sopra, che decide.
import type { Source } from "../types";

export default {
  "lavoro.disaccordo.inAttesa": "Esito contestato · decisione in sospeso",
  "lavoro.disaccordo.vedi": "Vai al disaccordo",
  "lavoro.disaccordo.aperte": "Solo aperte, inclusi i disaccordi ({n})",
  "lavoro.disaccordo.mie": "Solo obbligatorie che puoi completare ({n})",
  "lavoro.disaccordo.tutte": "Mostra tutte le domande",
  "lavoro.disaccordo.restano": "Restano da compilare {n} risposte obbligatorie di tua competenza.",
  "lavoro.disaccordo.titolo": "Disaccordo sull'esito",
  "lavoro.disaccordo.apri": "Non sono d'accordo con l'esito",
  "lavoro.disaccordo.apriAiuto":
    "La valutazione sale al livello sopra chi ha deciso, che conferma l'esito o lo cambia. Finché non decide, la valutazione conta come aperta.",
  "lavoro.disaccordo.perche": "Perché non sei d'accordo",
  "lavoro.disaccordo.invia": "Manda al livello sopra",
  "lavoro.disaccordo.annulla": "Annulla",
  "lavoro.disaccordo.aperto": "In attesa della decisione: decide {who}.",
  "lavoro.disaccordo.confermato": "Esito confermato: resta «{after}».",
  "lavoro.disaccordo.cambiato": "Esito cambiato: da «{before}» a «{after}».",
  "lavoro.disaccordo.di": "Aperto da {who} · {when}",
  "lavoro.disaccordo.decisoDa": "Deciso da {who} · {when}",
  "lavoro.disaccordo.prima": "Esito di prima: «{before}», di {who}",
  "lavoro.disaccordo.ufficio":
    "Decidi d'ufficio, da amministratore, al posto di chi dovrebbe farlo — {who}. La motivazione resta nella storia.",
  "lavoro.disaccordo.decidiAiuto":
    "Conferma l'esito o scegline un altro. Se serve, prima rivedi le prescrizioni qui sopra.",
  "lavoro.disaccordo.esito": "Esito dopo il disaccordo",
  "lavoro.disaccordo.attuale": "esito attuale",
  "lavoro.disaccordo.motivo": "Perché decidi così",
  "lavoro.disaccordo.conferma": "Conferma l'esito",
  "lavoro.disaccordo.cambia": "Cambia l'esito",
  "lavoro.disaccordo.coda": "Disaccordi da decidere",
  "lavoro.disaccordo.codaAiuto":
    "Chi ha chiesto la valutazione non è d'accordo con l'esito del tuo team: confermi o cambi tu.",
  "lavoro.notifications.review.dispute": "{actor} non è d'accordo con l'esito di {key} (<b>{outcome}</b>): decidi tu",
  "lavoro.notifications.review.dispute_confirmed": "Disaccordo su {key}: l'esito resta <b>{outcome}</b>",
  "lavoro.notifications.review.dispute_changed": "Disaccordo su {key}: l'esito cambia in <b>{outcome}</b>",
  "lavoro.elementsections.h.reviewDisputeOpened":
    "non è d'accordo con l'esito della valutazione {what} ({outcome}): decide {who}",
  "lavoro.elementsections.h.reviewDisputeConfirmed":
    "ha deciso sul disaccordo: l'esito della valutazione {what} resta {outcome}",
  "lavoro.elementsections.h.reviewDisputeChanged":
    "ha deciso sul disaccordo: l'esito della valutazione {what} cambia da {previous} a {outcome}",
} satisfies Source;

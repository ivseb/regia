// Disaccordo sull'esito di una valutazione: sale al livello sopra, che decide.
import type { Source } from "../types";

export default {
  "work.disaccordo.inAttesa": "Esito contestato · decisione in sospeso",
  "work.disaccordo.vedi": "Vai al disaccordo",
  "work.disaccordo.aperte": "Solo aperte, inclusi i disaccordi ({n})",
  "work.disaccordo.mie": "Solo obbligatorie che puoi completare ({n})",
  "work.disaccordo.tutte": "Mostra tutte le domande",
  "work.disaccordo.restano": "Restano da compilare {n} risposte obbligatorie di tua competenza.",
  "work.disaccordo.titolo": "Disaccordo sull'esito",
  "work.disaccordo.apri": "Non sono d'accordo con l'esito",
  "work.disaccordo.apriAiuto":
    "La valutazione sale al livello sopra chi ha deciso, che conferma l'esito o lo cambia. Finché non decide, la valutazione conta come aperta.",
  "work.disaccordo.perche": "Perché non sei d'accordo",
  "work.disaccordo.invia": "Manda al livello sopra",
  "work.disaccordo.annulla": "Annulla",
  "work.disaccordo.aperto": "In attesa della decisione: decide {who}.",
  "work.disaccordo.confermato": "Esito confermato: resta «{after}».",
  "work.disaccordo.cambiato": "Esito cambiato: da «{before}» a «{after}».",
  "work.disaccordo.di": "Aperto da {who} · {when}",
  "work.disaccordo.decisoDa": "Deciso da {who} · {when}",
  "work.disaccordo.prima": "Esito di prima: «{before}», di {who}",
  "work.disaccordo.ufficio":
    "Decidi d'ufficio, da amministratore, al posto di chi dovrebbe farlo — {who}. La motivazione resta nella storia.",
  "work.disaccordo.decidiAiuto":
    "Conferma l'esito o scegline un altro. Se serve, prima rivedi le prescrizioni qui sopra.",
  "work.disaccordo.esito": "Esito dopo il disaccordo",
  "work.disaccordo.attuale": "esito attuale",
  "work.disaccordo.motivo": "Perché decidi così",
  "work.disaccordo.conferma": "Conferma l'esito",
  "work.disaccordo.cambia": "Cambia l'esito",
  "work.disaccordo.coda": "Disaccordi da decidere",
  "work.disaccordo.codaAiuto":
    "Chi ha chiesto la valutazione non è d'accordo con l'esito del tuo team: confermi o cambi tu.",
  "work.notifications.review.dispute": "{actor} non è d'accordo con l'esito di {key} (<b>{outcome}</b>): decidi tu",
  "work.notifications.review.dispute_confirmed": "Disaccordo su {key}: l'esito resta <b>{outcome}</b>",
  "work.notifications.review.dispute_changed": "Disaccordo su {key}: l'esito cambia in <b>{outcome}</b>",
  "work.elementsections.h.reviewDisputeOpened":
    "non è d'accordo con l'esito della valutazione {what} ({outcome}): decide {who}",
  "work.elementsections.h.reviewDisputeConfirmed":
    "ha deciso sul disaccordo: l'esito della valutazione {what} resta {outcome}",
  "work.elementsections.h.reviewDisputeChanged":
    "ha deciso sul disaccordo: l'esito della valutazione {what} cambia da {previous} a {outcome}",
} satisfies Source;

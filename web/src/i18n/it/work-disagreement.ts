// Disaccordo sull'esito di una valutazione: sale al livello sopra, che decide.
import type { Source } from "../types";

export default {
  "work.disaccordo.pending": "Esito contestato · decisione in sospeso",
  "work.disaccordo.vedi": "Vai al disaccordo",
  "work.disaccordo.aperte": "Solo aperte, inclusi i disaccordi ({n})",
  "work.disaccordo.mie": "Solo obbligatorie che puoi completare ({n})",
  "work.disaccordo.tutte": "Mostra tutte le domande",
  "work.disaccordo.remain": "Restano da compilare {n} risposte obbligatorie di tua competenza.",
  "work.disaccordo.titolo": "Disaccordo sull'esito",
  "work.disaccordo.open": "Non sono d'accordo con l'esito",
  "work.disaccordo.openHelp":
    "La valutazione sale al livello sopra chi ha deciso, che conferma l'esito o lo cambia. Finché non decide, la valutazione conta come aperta.",
  "work.disaccordo.why": "Perché non sei d'accordo",
  "work.disaccordo.send": "Manda al livello sopra",
  "work.disaccordo.annulla": "Annulla",
  "work.disaccordo.aperto": "In attesa della decisione: decide {who}.",
  "work.disaccordo.confirmed": "Esito confermato: resta «{after}».",
  "work.disaccordo.cambiato": "Esito cambiato: da «{before}» a «{after}».",
  "work.disaccordo.di": "Aperto da {who} · {when}",
  "work.disaccordo.decidedBy": "Deciso da {who} · {when}",
  "work.disaccordo.prima": "Esito di prima: «{before}», di {who}",
  "work.disaccordo.ufficio":
    "Decidi d'ufficio, da amministratore, al posto di chi dovrebbe farlo — {who}. La motivazione resta nella storia.",
  "work.disaccordo.decideHelp":
    "Conferma l'esito o scegline un altro. Se serve, prima rivedi le prescrizioni qui sopra.",
  "work.disaccordo.esito": "Esito dopo il disaccordo",
  "work.disaccordo.current": "esito attuale",
  "work.disaccordo.motivo": "Perché decidi così",
  "work.disaccordo.conferma": "Conferma l'esito",
  "work.disaccordo.cambia": "Cambia l'esito",
  "work.disaccordo.coda": "Disaccordi da decidere",
  "work.disaccordo.queueHelp":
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

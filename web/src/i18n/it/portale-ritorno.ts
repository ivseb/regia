// Portale del richiedente: richiesta tornata in bozza (modifica con il modulo, «Perché è tornata da te») e
// sponsor indicato dal richiedente (verifica di usabilità B4, G17).
import type { Source } from "../types";

export default {
  "portale.ritorno.whyBack": "Perché è tornata da te",
  "portale.ritorno.whyOutcome": "Perché è «{phase}»",
  "portale.ritorno.byWhen": "Scritto da {name} il {when}, passando da «{from}».",
  "portale.ritorno.when": "Scritto il {when}, passando da «{from}».",
  "portale.ritorno.whatNow":
    "Rispondi qui sotto (e correggi la richiesta con «Modifica la richiesta» se serve), poi reinviala.",
  "portale.ritorno.edit": "Modifica la richiesta",
  "portale.ritorno.editHint":
    "Si apre il modulo già compilato: cambi quello che serve e all'ultimo passo la invii di nuovo, oppure salvi e la invii più tardi.",
  "portale.ritorno.editTitle": "Modifica la richiesta",
  "portale.ritorno.editIntro":
    "Il modulo è già compilato con quello che avevi scritto. Cambia quello che serve: all'ultimo passo la invii di nuovo, oppure salvi e resta in bozza finché non la invii.",
  "portale.ritorno.saveEdit": "Salva le modifiche",
  "portale.ritorno.saveAndSend": "Salva e {label}",
  "portale.ritorno.cancelEdit": "Annulla le modifiche",
  "portale.azione.mancaInvio": "Per inviarla manca: {fields}.",
  "portale.azione.manca": "Per «{label}» manca: {fields}.",
  "portale.azione.bloccata": "«{label}» non è possibile ora: {why}.",
  "portale.ritorno.edited": "Modifiche salvate. Quando è pronta, inviala.",
  "portale.ritorno.sponsor": "Sponsor",
  "portale.ritorno.sponsorHint":
    "Chi, nella tua area, sostiene la richiesta e decide se finanziarla. Se non lo sai, lascia vuoto: lo indicherà il demand manager, la persona che raccoglie e valuta le richieste.",
  "portale.ritorno.sponsorSearch": "Cerca per nome",
  "portale.ritorno.sponsorResults": "Persone trovate",
  "portale.ritorno.sponsorNone": "Nessuna persona trovata con «{text}».",
  "portale.ritorno.sponsorChange": "Cambia",
  "portale.ritorno.sponsorChosen": "Persona scelta",
  "portale.ritorno.sponsorLater": "Lo indicherà il demand manager",
  "portale.ritorno.sponsorYou": "Puoi indicarlo tu con «Modifica la richiesta».",
} satisfies Source;

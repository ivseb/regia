// Portale del richiedente: richiesta tornata in bozza (modifica con il modulo, «Perché è tornata da te») e
// sponsor indicato dal richiedente.
import type { Source } from "../types";

export default {
  "portal.ritorno.whyBack": "Perché è tornata da te",
  "portal.ritorno.whyOutcome": "Perché è «{phase}»",
  "portal.ritorno.byWhen": "Scritto da {name} il {when}, passando da «{from}».",
  "portal.ritorno.when": "Scritto il {when}, passando da «{from}».",
  "portal.ritorno.whatNow":
    "Rispondi qui sotto (e correggi la richiesta con «Modifica la richiesta» se serve), poi reinviala.",
  "portal.ritorno.edit": "Modifica la richiesta",
  "portal.ritorno.editHint":
    "Si apre il modulo già compilato: cambi quello che serve e all'ultimo passo la invii di nuovo, oppure salvi e la invii più tardi.",
  "portal.ritorno.editTitle": "Modifica la richiesta",
  "portal.ritorno.editIntro":
    "Il modulo è già compilato con quello che avevi scritto. Cambia quello che serve: all'ultimo passo la invii di nuovo, oppure salvi e resta in bozza finché non la invii.",
  "portal.ritorno.saveEdit": "Salva le modifiche",
  "portal.ritorno.saveAndSend": "Salva e {label}",
  "portal.ritorno.cancelEdit": "Annulla le modifiche",
  "portal.azione.mancaInvio": "Per inviarla manca: {fields}.",
  "portal.azione.manca": "Per «{label}» manca: {fields}.",
  "portal.azione.bloccata": "«{label}» non è possibile ora: {why}.",
  "portal.ritorno.edited": "Modifiche salvate. Quando è pronta, inviala.",
  "portal.ritorno.sponsor": "Sponsor",
  "portal.ritorno.sponsorHint":
    "Chi, nella tua area, sostiene la richiesta e decide se finanziarla. Se non lo sai, lascia vuoto: lo indicherà il demand manager, la persona che raccoglie e valuta le richieste.",
  "portal.ritorno.sponsorSearch": "Cerca per nome",
  "portal.ritorno.sponsorResults": "Persone trovate",
  "portal.ritorno.sponsorNone": "Nessuna persona trovata con «{text}».",
  "portal.ritorno.sponsorChange": "Cambia",
  "portal.ritorno.sponsorChosen": "Persona scelta",
  "portal.ritorno.sponsorLater": "Lo indicherà il demand manager",
  "portal.ritorno.sponsorYou": "Puoi indicarlo tu con «Modifica la richiesta».",
} satisfies Source;

// Portale del richiedente: richiesta tornata in bozza (modifica con il modulo, «Perché è tornata da te») e
// sponsor indicato dal richiedente.
import type { Source } from "../types";

export default {
  "portal.return.whyBack": "Perché è tornata da te",
  "portal.return.whyOutcome": "Perché è «{phase}»",
  "portal.return.byWhen": "Scritto da {name} il {when}, passando da «{from}».",
  "portal.return.when": "Scritto il {when}, passando da «{from}».",
  "portal.return.whatNow":
    "Rispondi qui sotto (e correggi la richiesta con «Modifica la richiesta» se serve), poi reinviala.",
  "portal.return.edit": "Modifica la richiesta",
  "portal.return.editHint":
    "Si apre il modulo già compilato: cambi quello che serve e all'ultimo passo la invii di nuovo, oppure salvi e la invii più tardi.",
  "portal.return.editTitle": "Modifica la richiesta",
  "portal.return.editIntro":
    "Il modulo è già compilato con quello che avevi scritto. Cambia quello che serve: all'ultimo passo la invii di nuovo, oppure salvi e resta in bozza finché non la invii.",
  "portal.return.saveEdit": "Salva le modifiche",
  "portal.return.saveAndSend": "Salva e {label}",
  "portal.return.cancelEdit": "Annulla le modifiche",
  "portal.azione.missingSubmission": "Per inviarla manca: {fields}.",
  "portal.azione.manca": "Per «{label}» manca: {fields}.",
  "portal.azione.blocked": "«{label}» non è possibile ora: {why}.",
  "portal.return.edited": "Modifiche salvate. Quando è pronta, inviala.",
  "portal.return.sponsor": "Sponsor",
  "portal.return.sponsorHint":
    "Chi, nella tua area, sostiene la richiesta e decide se finanziarla. Se non lo sai, lascia vuoto: lo indicherà il demand manager, la persona che raccoglie e valuta le richieste.",
  "portal.return.sponsorSearch": "Cerca per nome",
  "portal.return.sponsorResults": "Persone trovate",
  "portal.return.sponsorNone": "Nessuna persona trovata con «{text}».",
  "portal.return.sponsorChange": "Cambia",
  "portal.return.sponsorChosen": "Persona scelta",
  "portal.return.sponsorLater": "Lo indicherà il demand manager",
  "portal.return.sponsorYou": "Puoi indicarlo tu con «Modifica la richiesta».",
} satisfies Source;

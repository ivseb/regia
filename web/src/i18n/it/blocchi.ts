// Blocchi per fase dei campi (internal/engine/fields_blocchi.go, pages/Blocchi.tsx).
import type { Source } from "../types";

export default {
  "blocchi.motivo": "Bloccato: {key} è in «{phase}» e questo dato si modifica fino a «{until}».",
  "blocchi.riporta": "Correggi la fase verso «{until}»…",
  "blocchi.chiedi": "Per cambiarlo chiedi a chi gestisce {key} di riportarla in «{until}» con «Correggi la fase».",
  "blocchi.richiedente": "La richiesta è già inviata: la modifichi di nuovo solo se ti viene rimandata in «{until}».",
  "blocchi.erroreRichiedente": "La richiesta è già stata inviata.",
  "blocchi.errore": "«{field}» non si modifica più in questa fase.",
  "blocchi.dopo": "Dopo la correzione {key} ripassa dalle fasi successive, approvazione compresa.",
  "blocchi.datiBloccati": "Alcuni dati sono bloccati in questa fase: hanno il lucchetto.",
  "blocchi.proposta.title": "Blocchi consigliati per «{type}»",
  "blocchi.proposta.intro":
    "Il processo di partenza blocca alcuni dati dopo certe fasi: chi deve cambiarli riporta l'elemento indietro con «Correggi la fase», e l'elemento ripassa dall'approvazione. Nella tua organizzazione non sono ancora in vigore.",
  "blocchi.proposta.item": "{name}: modificabile fino a «{until}»",
  "blocchi.proposta.richiedente": "Chi ha aperto la richiesta la modifica fino a «{until}», e di nuovo quando gli viene rimandata",
  "blocchi.proposta.accept": "Metti in vigore i blocchi",
  "blocchi.proposta.dismiss": "Scarta la proposta",
  "blocchi.config.title": "Modificabile fino a · {type}",
  "blocchi.config.intro":
    "Dopo la fase scelta il campo si vede in sola lettura, con il lucchetto e il motivo. Per cambiarlo si riporta l'elemento indietro con «Correggi la fase»: vale per tutti, amministratore compreso.",
  "blocchi.config.field": "Campo",
  "blocchi.config.until": "Modificabile",
  "blocchi.config.always": "Sempre",
  "blocchi.config.untilPhase": "fino a «{phase}»",
  "blocchi.config.kindField": "Campo personalizzato",
  "blocchi.config.kindData": "Dato del modulo",
  "blocchi.config.default": "consigliato: fino a «{phase}»",
  "blocchi.config.richiedente": "Modifiche di chi l'ha aperta",
  "blocchi.config.saved": "Salvato",
  "blocchi.assoc.label": "Modificabile fino a",
  "blocchi.assoc.suffix": " · modificabile fino a «{stage}»",
  "blocchi.baseline": "Date e stime della baseline {number} non si cambiano a mano: per cambiarle serve una change request, che approvata diventa la baseline successiva.",
} satisfies Source;

// Blocchi per fase dei campi (internal/engine/fields/fields_blocks.go, components/Blocks.tsx).
import type { Source } from "../types";

export default {
  "blocks.motivo": "Bloccato: {key} è in «{phase}» e questo dato si modifica fino a «{until}».",
  "blocks.carryOver": "Correggi la fase verso «{until}»…",
  "blocks.chiedi": "Per cambiarlo chiedi a chi gestisce {key} di riportarla in «{until}» con «Correggi la fase».",
  "blocks.richiedente": "La richiesta è già inviata: la modifichi di nuovo solo se ti viene rimandata in «{until}».",
  "blocks.requesterError": "La richiesta è già stata inviata.",
  "blocks.errore": "«{field}» non si modifica più in questa fase.",
  "blocks.dopo": "Dopo la correzione {key} ripassa dalle fasi successive, approvazione compresa.",
  "blocks.serve.errore": "«{field}» non si può svuotare.",
  "blocks.serve.motivo":
    "{key} è in «{phase}» e questo dato serve da «{since}» in poi (controllo «{gate}»): puoi cambiarlo, non toglierlo.",
  "blocks.serve.sempre":
    "{key} chiede questo dato fin da «{since}» (controllo «{gate}»): puoi cambiarlo, non toglierlo.",
  "blocks.serve.breve": "Serve da «{since}» in poi: si cambia, non si svuota.",
  "blocks.serve.breveCampo": "«{field}» serve da «{since}» in poi: si cambia, non si svuota.",
  "blocks.serve.officeField":
    "«{field}» serve da «{since}» in poi: se lo svuoti lo fai d'ufficio, da amministratore, e resta nella storia.",
  "blocks.serve.ufficio":
    "Serve da «{since}» in poi: se lo svuoti lo fai d'ufficio, da amministratore, e resta nella storia.",
  "blocks.serve.carryOver": "Per toglierlo, correggi la fase verso «{until}»…",
  "blocks.serve.chiedi": "Per toglierlo chiedi a chi gestisce {key} di riportarla in «{until}» con «Correggi la fase».",
  "blocks.proposta.title": "Blocchi consigliati per «{type}»",
  "blocks.proposta.intro":
    "Il processo di partenza blocca alcuni dati dopo certe fasi: chi deve cambiarli riporta l'elemento indietro con «Correggi la fase», e l'elemento ripassa dall'approvazione. Nella tua organizzazione non sono ancora in vigore.",
  "blocks.proposta.item": "{name}: modificabile fino a «{until}»",
  "blocks.proposta.richiedente":
    "Chi ha aperto la richiesta la modifica fino a «{until}», e di nuovo quando gli viene rimandata",
  "blocks.proposta.accept": "Metti in vigore i blocchi",
  "blocks.proposta.dismiss": "Scarta la proposta",
  "blocks.config.title": "Modificabile fino a · {type}",
  "blocks.config.intro":
    "Dopo la fase scelta il campo si vede in sola lettura, con il lucchetto e il motivo. Per cambiarlo si riporta l'elemento indietro con «Correggi la fase». Solo l'amministratore dell'organizzazione può cambiarlo lo stesso, d'ufficio: resta nella storia.",
  "blocks.config.field": "Campo",
  "blocks.config.until": "Modificabile",
  "blocks.config.always": "Sempre",
  "blocks.config.untilPhase": "fino a «{phase}»",
  "blocks.config.kindField": "Campo personalizzato",
  "blocks.config.kindData": "Dato del modulo",
  "blocks.config.default": "consigliato: fino a «{phase}»",
  "blocks.config.richiedente": "Modifiche di chi l'ha aperta",
  "blocks.config.saved": "Salvato",
  "blocks.assoc.label": "Modificabile fino a",
  "blocks.assoc.suffix": " · modificabile fino a «{stage}»",
  "blocks.baseline":
    "Date e stime della baseline {number} non si cambiano a mano: per cambiarle serve una change request, che approvata diventa la baseline successiva.",
} satisfies Source;

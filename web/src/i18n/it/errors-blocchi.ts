// Messaggi dei campi bloccati per fase (internal/engine/fields_blocchi.go).
import type { Source } from "../types";

export default {
  "errors.validation.field_locked":
    "«{field}» è bloccato: {key} è in «{phase}» e il dato si modifica fino a «{until}». Per cambiarlo riporta {key} in «{until}» con «Correggi la fase».",
  "errors.validation.field_locked_requester": "{key} è già in «{phase}»: chi l'ha aperta la modifica solo quando gli viene rimandata in «{until}».",
  "errors.validation.needed_by_phase":
    "«{field}» non si può svuotare: {key} è in «{phase}» e il dato serve da «{since}» in poi (controllo «{gate}»). Puoi cambiarlo; per toglierlo riporta {key} in «{until}» con «Correggi la fase».",
  "errors.validation.needed_always": "«{field}» non si può svuotare: {key} lo chiede fin da «{since}» (controllo «{gate}»). Puoi cambiarlo, non toglierlo.",
  "errors.validation.field_lock_no_proposal": "Non c'è una proposta di blocchi da decidere per questo tipo.",
} satisfies Source;

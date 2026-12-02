// Messaggi di validazione dei sostituti per assenza (internal/engine/approval/sostituti.go).
import type { Source } from "../types";

export default {
  "errors.validation.delegation.self": "Non puoi essere il sostituto di te stesso: scegli un'altra persona.",
  "errors.validation.delegation.member_inactive": "{name} non è attivo in Regia: scegli un'altra persona.",
  "errors.validation.delegation.not_eligible": "{name} non può fare da sostituto: usa solo il portale, è un revisore o un servizio.",
  "errors.validation.delegation.dates": "L'ultimo giorno viene prima del primo: controlla le date.",
  "errors.validation.delegation.past": "Il periodo è già finito: scegli date da oggi in poi.",
  "errors.validation.delegation.too_long": "Il periodo è troppo lungo: al massimo un anno ({max} giorni).",
  "errors.validation.delegation.overlap": "In quei giorni c'è già un sostituto: {name}, dal {from} al {to}. Revoca quello o cambia le date.",
  "errors.validation.delegation.cycle": "{name} è assente dal {from} al {to} e il suo sostituto è proprio chi ora si assenta: due persone non possono sostituirsi a vicenda nello stesso periodo.",
  "errors.validation.delegation.chain": "{name} è assente dal {from} al {to} (lo sostituisce {substitute}): scegli un'altra persona o cambia le date.",
  "errors.validation.delegation.ended": "Questa sostituzione è già finita: non c'è niente da revocare.",
} satisfies Source;

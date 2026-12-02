import type { Source } from "../types";

export default {
  "errors.validation.avvisi.event": "Scegli quando deve partire l'avviso.",
  "errors.validation.avvisi.stage_required": "Scegli la fase in cui deve partire l'avviso.",
  "errors.validation.avvisi.stage_unknown": "Il processo non ha la fase «{stage}»: scegli una fase del processo.",
  "errors.validation.avvisi.no_recipients": "Scegli almeno una persona, un gruppo, un ruolo o un organo da avvisare.",
  "errors.validation.avvisi.too_many": "Troppi destinatari: al massimo {max}. Usa un gruppo.",
  "errors.validation.avvisi.recipient_kind": "Il tipo di destinatario non è valido.",
  "errors.validation.avvisi.recipient_unknown": "Uno dei destinatari non esiste più: scegline un altro.",
} satisfies Source;

// Separazione dei passi di approvazione (internal/engine/approval/approval.go): chi ha chiesto
// l'approvazione o ne ha deciso un passo non decide un altro passo della stessa richiesta; il sostituto
// che decide già un altro passo dello stesso iter (approval/sostituti_iter.go).
import type { Source } from "../types";

export default {
  "separazione.byAdmin": "Questo passo non è tuo: lo decidi d'ufficio, da amministratore. La decisione resta segnata così nella storia e nell'audit.",
  "separazione.byAdmin.reason": "Perché decidi d'ufficio (lo legge chi avrebbe deciso)",
  "separazione.notYou.decided": "Hai già deciso un altro passo di questa approvazione: questo lo decidono gli altri del passo o il loro sostituto.",
  "separazione.notYou.requested": "Hai chiesto tu questa approvazione: la decidono gli altri del passo o il loro sostituto.",
} satisfies Source;

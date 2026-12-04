// Messaggi di validazione della riassegnazione di un passo di approvazione (internal/engine/approval/riassegna.go).
import type { Source } from "../types";

export default {
  "errors.validation.approval.reassign_reason": "Scrivi perché riassegni il passo: resta nella storia della richiesta.",
  "errors.validation.approval.reassign_closed": "Il passo è già deciso o la richiesta è chiusa: non si può riassegnare.",
  "errors.validation.approval.reassign_member": "Scegli una persona attiva dell'organizzazione (non un utente del solo portale).",
  "errors.validation.approval.reassign_requester": "Chi ha chiesto l'approvazione non può deciderla: scegli un'altra persona.",
  "errors.validation.approval.reassign_same": "Il passo è già di questa persona.",
  "errors.validation.approval.reassign_excluded": "Questa persona ha chiesto l'approvazione o ne ha già deciso un altro passo: scegli un'altra persona.",
  "errors.validation.approval.admin_reason": "Scrivi perché decidi d'ufficio: resta nella storia della richiesta e lo legge chi avrebbe deciso.",
} satisfies Source;

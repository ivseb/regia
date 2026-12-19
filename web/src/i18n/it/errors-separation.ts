// Errori della separazione dei compiti e del ricalcolo di chi firma (internal/platform/separation,
// internal/modules/assignments/separation.go, internal/engine/approval/signer_level.go).
import type { Source } from "../types";

export default {
  "errors.validation.separation.blocked":
    "I ruoli {roles} sono incompatibili per {members}: l'organizzazione non consente di assegnarli insieme.",
  "errors.validation.approval.recompute_reason": "Scrivi perché ricalcoli chi firma: resta nel registro.",
  "errors.validation.approval.recompute_closed":
    "Il passo è già deciso o non chiede un ruolo: non c'è nulla da ricalcolare.",
  "errors.validation.approval.recompute_nobody": "Nessuno ha più il ruolo: assegnalo prima di ricalcolare.",
} satisfies Source;

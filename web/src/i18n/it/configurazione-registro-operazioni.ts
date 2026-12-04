// Registro di audit: operazioni fuori produzione (internal/modules/devsecops/ops.go, opsview.go).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.devsecops.ops_action": "Azione consentita creata o modificata",
  "configurazione.audit.action.devsecops.ops_approve": "File di un'azione approvato",
  "configurazione.audit.action.devsecops.ops_revoke": "Approvazione di un file tolta",
  "configurazione.audit.action.devsecops.ops_check": "File delle azioni verificati",
  "configurazione.audit.action.devsecops.ops_settings": "Limiti delle operazioni modificati",
  "configurazione.audit.action.devsecops.ops_request": "Operazione richiesta",
  "configurazione.audit.action.devsecops.ops_status": "Stato di un'operazione aggiornato dal CI",
} satisfies Source;

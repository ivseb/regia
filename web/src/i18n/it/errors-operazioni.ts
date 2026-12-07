// Errori delle operazioni fuori produzione (internal/modules/devsecops/ops.go, opsview.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.ops_engine": "Questo motore non è disponibile.",
  "errors.validation.devsecops.ops_workflow": "Indica il file del workflow o della pipeline (su GitHub sta in .github/workflows/, su Gitea in .gitea/workflows/ o .github/workflows/, e finisce con .yml).",
  "errors.validation.devsecops.ops_ref": "Indica il ramo su cui gira l'azione (per esempio main).",
  "errors.validation.devsecops.ops_integration": "Scegli l'integrazione del motore.",
  "errors.validation.devsecops.ops_sha": "Scrivi lo SHA del file per intero (40 o 64 caratteri esadecimali).",
  "errors.validation.devsecops.ops_finding_closed": "La vulnerabilità non è più da correggere.",
  "errors.validation.devsecops.service_archived": "Il servizio è archiviato: ripristinalo in Configurazione per avviare azioni.",
  "errors.validation.devsecops.ops_no_action": "Per questo servizio non c'è un'azione consentita di questo tipo.",
  "errors.validation.devsecops.ops_read_only": "Regia qui può solo leggere: manca la credenziale per avviare.",
  "errors.validation.devsecops.ops_not_approved": "La sicurezza non ha ancora approvato il file di questa azione.",
  "errors.validation.devsecops.ops_production": "La produzione passa solo dal cancello di rilascio: Regia non avvia azioni in produzione.",
  "errors.validation.devsecops.ops_rate_service": "Al massimo {max} richieste all'ora per questo servizio: riprova più tardi.",
  "errors.validation.devsecops.ops_rate_tenant": "Al massimo {max} richieste all'ora per l'organizzazione: riprova più tardi.",
  "errors.validation.devsecops.ops_sha_changed": "Il file del workflow è cambiato: la sicurezza deve riapprovarlo prima di avviare.",
  "errors.validation.devsecops.ops_update_closed": "L'aggiornamento è già chiuso.",
  "errors.validation.devsecops.ops_update_not_pending": "L'aggiornamento non è in attesa di approvazione: la proposta c'è già o Renovate non l'ha trovato.",
  "errors.validation.devsecops.ops_checks_not_passed": "Si unisce solo una proposta pronta, con i controlli riusciti sull'ultimo commit.",
  "errors.validation.devsecops.ops_no_pull": "Su questo ramo non c'è una pull request aperta.",
  "errors.validation.devsecops.ops_not_temporary": "Da qui si spengono solo gli ambienti temporanei di questa applicazione.",
  "errors.validation.devsecops.ops_update_branch": "Il ramo dell'aggiornamento non è valido: Regia non lo passa al workflow.",
  "errors.validation.devsecops.ops_closed": "L'operazione è già chiusa.",
} satisfies Source;

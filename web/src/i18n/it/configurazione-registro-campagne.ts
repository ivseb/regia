// Registro di audit: Renovate governato e campagne (internal/modules/devsecops/renovate.go, campaigns.go).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.devsecops.campaign_open": "Campagna aperta",
  "configurazione.audit.action.devsecops.campaign_close": "Campagna chiusa",
  "configurazione.audit.action.devsecops.recipe_save": "Ricetta salvata",
  "configurazione.audit.action.devsecops.renovate_policy": "Politica di Renovate modificata",
  "configurazione.audit.action.devsecops.renovate_pr": "Configurazione di Renovate proposta con una pull request",
  "configurazione.audit.action.devsecops.dependency_updates": "Aggiornamenti delle dipendenze ricevuti",
} satisfies Source;

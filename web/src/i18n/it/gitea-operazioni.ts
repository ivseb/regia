// Gitea nelle operazioni fuori produzione (Configurazione → Vulnerabilità → Azioni consentite) e
// nella proposta della configurazione di Renovate (internal/modules/devsecops/connectors/gitea).
import type { Source } from "../types";

export default {
  "gitea.operazioni.motore": "Gitea Actions",
  "gitea.operazioni.credenziale_hint":
    "Su Gitea non ci sono App: serve un token di Gitea con il permesso di scrittura sul repository, diverso da quello di lettura dell'integrazione. Regia lo conserva cifrato e non lo mostra più.",
  "gitea.operazioni.credenziale_app": "Dalla GitHub App «azioni» dell'integrazione",
  "gitea.operazioni.credenziale_app_hint":
    "La credenziale di avvio viene dalla GitHub App «azioni» configurata nell'integrazione: il token qui è facoltativo e, se lo imposti, vale al suo posto.",
  "gitea.operazioni.rnv.via": "La pull request si apre su {via}, su un ramo nuovo: mai sul ramo principale.",
} satisfies Source;

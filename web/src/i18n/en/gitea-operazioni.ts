// Gitea in operations outside production (Configuration → Vulnerabilities → Allowed actions) and
// in the Renovate configuration proposal (internal/modules/devsecops/connectors/gitea).
import type { Translation } from "../types";
import type it from "../it/gitea-operazioni";

export default {
  "gitea.operazioni.motore": "Gitea Actions",
  "gitea.operazioni.credenziale_hint":
    "Gitea has no Apps: you need a Gitea token with write permission on the repository, different from the integration's read token. Regia stores it encrypted and never shows it again.",
  "gitea.operazioni.credenziale_app": "From the integration's «actions» GitHub App",
  "gitea.operazioni.credenziale_app_hint":
    "The trigger credential comes from the «actions» GitHub App configured in the integration: the token here is optional and, if you set it, it is used instead.",
  "gitea.operazioni.rnv.via": "The pull request opens on {via}, on a new branch: never on the main branch.",
} satisfies Translation<typeof it>;

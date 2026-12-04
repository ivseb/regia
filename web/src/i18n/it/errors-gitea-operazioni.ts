// Errori del connettore Gitea nelle operazioni e nella proposta di Renovate
// (internal/modules/devsecops/connectors/gitea/renovate.go).
import type { Source } from "../types";

export default {
  "errors.renovate.gitea": "Gitea non ha accettato la richiesta.",
} satisfies Source;

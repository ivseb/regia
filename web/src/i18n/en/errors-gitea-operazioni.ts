// Errors of the Gitea connector in operations and in the Renovate proposal
// (internal/modules/devsecops/connectors/gitea/renovate.go).
import type { Translation } from "../types";
import type it from "../it/errors-gitea-operazioni";

export default {
  "errors.renovate.gitea": "Gitea did not accept the request.",
} satisfies Translation<typeof it>;

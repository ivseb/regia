// Dependency updates read by the connectors: pull requests opened by the bots
// (internal/modules/devsecops/connectors/github/updates.go; Gitea page).
import type { Source } from "../types";

export default {
  "aggiornamenti.robot.authors": "Update authors",
  "aggiornamenti.robot.authorsPh": "renovate",
  "aggiornamenti.robot.authorsHelp":
    "Pull requests opened by renovate[bot] and dependabot[bot] are always read as dependency updates, with no CI job. Add other authors here, one per line or comma separated: for example the user your self-hosted Renovate runs as.",
} satisfies Source;

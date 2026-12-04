// Errors of the one-click GitHub App (internal/modules/devsecops/connectors/github/manifest.go).
import type { Translation } from "../types";
import type it from "../it/errors-github-app";

export default {
  "errors.github_app.state": "The App creation request has expired or is not yours: start again from Regia.",
  "errors.github_app.installation": "The installation does not belong to any App created by Regia in this organization.",
  "errors.github_app.conversion": "GitHub did not hand over the App: try creating it again.",
} satisfies Translation<typeof it>;

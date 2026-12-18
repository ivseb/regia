// One-click GitHub App (pages/GitHubApp.tsx): creation from the manifest, installation, the "actions" App.
import type { Translation } from "../types";
import type it from "../it/github-app";

export default {
  "github.app.wizard.title": "Connect GitHub with an App (recommended)",
  "github.app.wizard.intro":
    "Regia sets up a read-only App on GitHub for you: no keys to copy. Permissions are minimal and the credential renews itself.",
  "github.app.wizard.step1": "Enter the GitHub account or organization that owns the repositories.",
  "github.app.wizard.step2": 'On GitHub, check the name and permissions and press "Create GitHub App".',
  "github.app.wizard.step3":
    "GitHub asks which repositories to install it on: choose the ones of your applications. Then you come back here and Regia is connected.",
  "github.app.wizard.owner": "GitHub account or organization",
  "github.app.wizard.ownerPh": "for example acme",
  "github.app.wizard.ownerHelp": "It is the name in the repository addresses: github.com/<name>/…",
  "github.app.wizard.ownerType": "What it is",
  "github.app.wizard.ownerAuto": "Let Regia find out",
  "github.app.wizard.ownerOrg": "An organization",
  "github.app.wizard.ownerUser": "My personal account",
  "github.app.wizard.more": "More options",
  "github.app.wizard.name": "Integration name in Regia",
  "github.app.wizard.baseUrl": "GitHub address",
  "github.app.wizard.baseUrlHelp":
    "Keep https://api.github.com for github.com; for GitHub Enterprise Server enter the instance address.",
  "github.app.wizard.manual": "Prefer to enter App ID, key or a token by hand?",
  "github.app.wizard.go": "Create the App on GitHub",
  "github.app.perms.title": "Permissions the App asks for",
  "github.app.perms.read":
    "Read-only: Metadata, Contents, Deployments, Checks, Pull requests, Actions, Commit statuses. No write permission.",
  "github.app.perms.actions":
    "Write: Actions (start workflows), Contents and Pull requests (open pull requests), Workflows (propose files in .github/workflows). Read: Metadata.",
  "github.app.read.pendingTitle": "The App is created but not installed yet",
  "github.app.read.pendingText":
    "Until you install it on the repositories, Regia reads nothing from GitHub. Install it and come back: the connection completes by itself.",
  "github.app.read.install": "Install the App on GitHub",
  "github.app.read.tokenTitle": "This integration uses a token",
  "github.app.read.tokenText":
    "With a GitHub App permissions are minimal, the credential renews itself and nobody lends their own account. The token stays in use until the App is installed.",
  "github.app.read.switch": "Switch to a GitHub App",
  "github.app.actions.title": "App for actions (optional)",
  "github.app.actions.why":
    'Needed only if you want Regia to start "Rerun the analysis" and "Prepare the fix" in CI and open adoption and Renovate pull requests. It has write permissions: install it only on the chosen repositories. The read App stays separate.',
  "github.app.actions.create": "Create the App for actions",
  "github.app.actions.pendingText":
    "The App for actions is created. Install it only on the repositories where Regia may start actions.",
  "github.app.actions.install": "Install it on the chosen repositories",
  "github.app.actions.ready": "Installed",
  "github.app.actions.repos": "Change repositories",
  "github.app.actions.remove": "Disconnect",
  "github.app.actions.removeConfirm": "Disconnect the App for actions",
  "github.app.actions.details": "Permissions and how it works",
  "github.app.actions.detailsText":
    "Catalog actions without their own token start with this App; adoption and Renovate pull requests are opened by this App, while reading stays with the read App. Disconnecting does not delete it from GitHub: to remove it entirely, uninstall it there.",
  "github.app.return.readOk": "GitHub is connected with the App",
  "github.app.return.readNext":
    "Now link the repositories to the applications (Repositories tab) and test the connection.",
  "github.app.return.actionsOk": "The App for actions is installed",
  "github.app.return.actionsNext":
    "Security can now approve the workflow files in the allowed actions: actions without their own token will start with this App.",
  "github.app.return.error": "Connecting to GitHub did not succeed",
  "github.app.return.close": "Close",
} satisfies Translation<typeof it>;

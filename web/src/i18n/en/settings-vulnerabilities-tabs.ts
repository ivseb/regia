// Traduzione inglese di it/settings-vulnerabilities-tabs.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-vulnerabilities-tabs";

export default {
  "settings.vuln.schede.titolo": "Parts of the configuration",
  "settings.vuln.schede.intro":
    "Here you decide how Regia handles vulnerabilities: by when they must be fixed, who approves exceptions, how fixes are prepared, what it may start in CI and how dependencies are updated. Each tab is a part of its own: it saves on its own and you do not need to do them all at once.",
  "settings.vuln.scheda.scadenze": "Deadlines",
  "settings.vuln.scheda.eccezioni": "Exceptions",
  "settings.vuln.scheda.correzioni": "Fixes",
  "settings.vuln.scheda.azioni": "Actions in CI",
  "settings.vuln.scheda.renovate": "Renovate",
  "settings.vuln.scheda.storico": "History",

  "settings.vuln.punto.titolo": "Where you stand",
  "settings.vuln.punto.scadenze_default": "starting values, not saved yet",
  "settings.vuln.punto.scadenze_ok": "chosen and saved",
  "settings.vuln.punto.correzioni_default": "default policy",
  "settings.vuln.punto.correzioni_ok": "policy chosen",
  "settings.vuln.punto.renovate_default": "default policy",
  "settings.vuln.punto.renovate_ok": "policy chosen",
  "settings.vuln.punto.azione_manca": '"{azione}" is missing',
  "settings.vuln.punto.azione_stato": '"{azione}" {stato}',
  "settings.vuln.punto.vai": "Open",

  "settings.vuln.apre.cosa": "What it is for",
  "settings.vuln.apre.quando": "When to change it",
  "settings.vuln.apre.chi": "Who changes it",
  "settings.vuln.apre.scadenze.cosa":
    "It says within how many days a vulnerability must be fixed, depending on how severe it is and how much the application matters, and who is notified when the deadline gets close or passes.",
  "settings.vuln.apre.scadenze.quando":
    "At the start, to set the rules; afterwards only if the security policy changes. Before saving you see how many of today's vulnerabilities would be overdue.",
  "settings.vuln.apre.scadenze.chi": "Whoever administers DevSecOps.",
  "settings.vuln.apre.eccezioni.cosa":
    "An exception is the decision not to fix a vulnerability (for now). Here you choose who must approve it, possibly differently by severity.",
  "settings.vuln.apre.eccezioni.quando": "Once, when you decide who takes responsibility for accepted risks.",
  "settings.vuln.apre.eccezioni.chi": "Whoever administers DevSecOps, in agreement with security.",
  "settings.vuln.apre.correzioni.cosa":
    "A fix can update only the lockfile, move up a version or force a package. Here you say which paths are allowed on their own and which must be reviewed, depending on the application.",
  "settings.vuln.apre.correzioni.quando":
    "When the first fixes arrive and you want to decide how much to leave to automation.",
  "settings.vuln.apre.correzioni.chi": "Security.",
  "settings.vuln.apre.azioni.cosa":
    'Regia can start two jobs in CI, never in production: "Rerun the analysis" (rebuilds a service\'s SBOM and scan) and "Prepare the fix" (opens a fix proposal). Here you say which workflow to use and approve its content: if the file changes, the action stops until you approve it again.',
  "settings.vuln.apre.azioni.quando":
    "When you want teams to rerun the analysis or have Regia prepare the fix; and every time a workflow file changes.",
  "settings.vuln.apre.azioni.chi":
    "Security approves the files; whoever administers the integration provides the start credential.",
  "settings.vuln.apre.renovate.cosa":
    "Renovate and Dependabot open the pull requests that update dependencies on their own. Here you decide how long to wait before proposing a new version and what may merge on its own, by criticality; Regia generates the Renovate file for each repository.",
  "settings.vuln.apre.renovate.quando":
    "When you start using Renovate, or if automatic updates are too many or too few.",
  "settings.vuln.apre.renovate.chi": "Security, after hearing the teams.",
  "settings.vuln.apre.storico.cosa":
    "The latest changes to this configuration: who, when, what. From here you can also go back to earlier values.",
  "settings.vuln.apre.storico.quando": "When something behaves differently from yesterday.",
  "settings.vuln.apre.storico.chi": "Anyone who can see the configuration.",
} satisfies Translation<typeof it>;

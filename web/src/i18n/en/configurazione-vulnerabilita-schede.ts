import type { Translation } from "../types";
import type it from "../it/configurazione-vulnerabilita-schede";

export default {
  "configurazione.vuln.schede.titolo": "Parts of the configuration",
  "configurazione.vuln.schede.intro":
    "Here you decide how Regia handles vulnerabilities: by when they must be fixed, who approves exceptions, how fixes are prepared, what it may start in CI and how dependencies are updated. Each tab is a part of its own: it saves on its own and you do not need to do them all at once.",
  "configurazione.vuln.scheda.scadenze": "Deadlines",
  "configurazione.vuln.scheda.eccezioni": "Exceptions",
  "configurazione.vuln.scheda.correzioni": "Fixes",
  "configurazione.vuln.scheda.azioni": "Actions in CI",
  "configurazione.vuln.scheda.renovate": "Renovate",
  "configurazione.vuln.scheda.storico": "History",

  "configurazione.vuln.punto.titolo": "Where you stand",
  "configurazione.vuln.punto.scadenze_default": "starting values, not saved yet",
  "configurazione.vuln.punto.scadenze_ok": "chosen and saved",
  "configurazione.vuln.punto.correzioni_default": "default policy",
  "configurazione.vuln.punto.correzioni_ok": "policy chosen",
  "configurazione.vuln.punto.renovate_default": "default policy",
  "configurazione.vuln.punto.renovate_ok": "policy chosen",
  "configurazione.vuln.punto.azione_manca": '"{azione}" is missing',
  "configurazione.vuln.punto.azione_stato": '"{azione}" {stato}',
  "configurazione.vuln.punto.vai": "Open",

  "configurazione.vuln.apre.cosa": "What it is for",
  "configurazione.vuln.apre.quando": "When to change it",
  "configurazione.vuln.apre.chi": "Who changes it",
  "configurazione.vuln.apre.scadenze.cosa":
    "It says within how many days a vulnerability must be fixed, depending on how severe it is and how much the application matters, and who is notified when the deadline gets close or passes.",
  "configurazione.vuln.apre.scadenze.quando":
    "At the start, to set the rules; afterwards only if the security policy changes. Before saving you see how many of today's vulnerabilities would be overdue.",
  "configurazione.vuln.apre.scadenze.chi": "Whoever administers DevSecOps.",
  "configurazione.vuln.apre.eccezioni.cosa":
    "An exception is the decision not to fix a vulnerability (for now). Here you choose who must approve it, possibly differently by severity.",
  "configurazione.vuln.apre.eccezioni.quando": "Once, when you decide who takes responsibility for accepted risks.",
  "configurazione.vuln.apre.eccezioni.chi": "Whoever administers DevSecOps, in agreement with security.",
  "configurazione.vuln.apre.correzioni.cosa":
    "A fix can update only the lockfile, move up a version or force a package. Here you say which paths are allowed on their own and which must be reviewed, depending on the application.",
  "configurazione.vuln.apre.correzioni.quando":
    "When the first fixes arrive and you want to decide how much to leave to automation.",
  "configurazione.vuln.apre.correzioni.chi": "Security.",
  "configurazione.vuln.apre.azioni.cosa":
    'Regia can start two jobs in CI, never in production: "Rerun the analysis" (rebuilds a service\'s SBOM and scan) and "Prepare the fix" (opens a fix proposal). Here you say which workflow to use and approve its content: if the file changes, the action stops until you approve it again.',
  "configurazione.vuln.apre.azioni.quando":
    "When you want teams to rerun the analysis or have Regia prepare the fix; and every time a workflow file changes.",
  "configurazione.vuln.apre.azioni.chi":
    "Security approves the files; whoever administers the integration provides the start credential.",
  "configurazione.vuln.apre.renovate.cosa":
    "Renovate and Dependabot open the pull requests that update dependencies on their own. Here you decide how long to wait before proposing a new version and what may merge on its own, by criticality; Regia generates the Renovate file for each repository.",
  "configurazione.vuln.apre.renovate.quando":
    "When you start using Renovate, or if automatic updates are too many or too few.",
  "configurazione.vuln.apre.renovate.chi": "Security, after hearing the teams.",
  "configurazione.vuln.apre.storico.cosa":
    "The latest changes to this configuration: who, when, what. From here you can also go back to earlier values.",
  "configurazione.vuln.apre.storico.quando": "When something behaves differently from yesterday.",
  "configurazione.vuln.apre.storico.chi": "Anyone who can see the configuration.",
} satisfies Translation<typeof it>;

// Traduzione inglese di it/settings-vulnerabilities-tabs.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-vulnerabilities-tabs";

export default {
  "settings.vuln.schede.titolo": "Parts of the configuration",
  "settings.vuln.schede.intro":
    "Here you decide how Regia handles vulnerabilities: by when they must be fixed, who approves exceptions, how fixes are prepared, what it may start in CI and how dependencies are updated. Each tab is a part of its own: it saves on its own and you do not need to do them all at once.",
  "settings.vuln.scheda.deadlines": "Deadlines",
  "settings.vuln.scheda.exceptions": "Exceptions",
  "settings.vuln.scheda.fixes": "Fixes",
  "settings.vuln.scheda.actions": "Actions in CI",
  "settings.vuln.scheda.renovate": "Renovate",
  "settings.vuln.scheda.history": "History",

  "settings.vuln.punto.titolo": "Where you stand",
  "settings.vuln.punto.default_deadlines": "starting values, not saved yet",
  "settings.vuln.punto.deadlines_ok": "chosen and saved",
  "settings.vuln.punto.default_fixes": "default policy",
  "settings.vuln.punto.fixes_ok": "policy chosen",
  "settings.vuln.punto.renovate_default": "default policy",
  "settings.vuln.punto.renovate_ok": "policy chosen",
  "settings.vuln.punto.action_missing": '"{azione}" is missing',
  "settings.vuln.punto.action_status": '"{azione}" {stato}',
  "settings.vuln.punto.vai": "Open",

  "settings.vuln.apre.cosa": "What it is for",
  "settings.vuln.apre.quando": "When to change it",
  "settings.vuln.apre.chi": "Who changes it",
  "settings.vuln.apre.deadlines.cosa":
    "It says within how many days a vulnerability must be fixed, depending on how severe it is and how much the application matters, and who is notified when the deadline gets close or passes.",
  "settings.vuln.apre.deadlines.quando":
    "At the start, to set the rules; afterwards only if the security policy changes. Before saving you see how many of today's vulnerabilities would be overdue.",
  "settings.vuln.apre.deadlines.chi": "Whoever administers DevSecOps.",
  "settings.vuln.apre.exceptions.cosa":
    "An exception is the decision not to fix a vulnerability (for now). Here you choose who must approve it, possibly differently by severity.",
  "settings.vuln.apre.exceptions.quando": "Once, when you decide who takes responsibility for accepted risks.",
  "settings.vuln.apre.exceptions.chi": "Whoever administers DevSecOps, in agreement with security.",
  "settings.vuln.apre.fixes.cosa":
    "A fix can update only the lockfile, move up a version or force a package. Here you say which paths are allowed on their own and which must be reviewed, depending on the application.",
  "settings.vuln.apre.fixes.quando":
    "When the first fixes arrive and you want to decide how much to leave to automation.",
  "settings.vuln.apre.fixes.chi": "Security.",
  "settings.vuln.apre.actions.cosa":
    'Regia can start two jobs in CI, never in production: "Rerun the analysis" (rebuilds a service\'s SBOM and scan) and "Prepare the fix" (opens a fix proposal). Here you say which workflow to use and approve its content: if the file changes, the action stops until you approve it again.',
  "settings.vuln.apre.actions.quando":
    "When you want teams to rerun the analysis or have Regia prepare the fix; and every time a workflow file changes.",
  "settings.vuln.apre.actions.chi":
    "Security approves the files; whoever administers the integration provides the start credential.",
  "settings.vuln.apre.renovate.cosa":
    "Renovate and Dependabot open the pull requests that update dependencies on their own. Here you decide how long to wait before proposing a new version and what may merge on its own, by criticality; Regia generates the Renovate file for each repository.",
  "settings.vuln.apre.renovate.quando":
    "When you start using Renovate, or if automatic updates are too many or too few.",
  "settings.vuln.apre.renovate.chi": "Security, after hearing the teams.",
  "settings.vuln.apre.history.cosa":
    "The latest changes to this configuration: who, when, what. From here you can also go back to earlier values.",
  "settings.vuln.apre.history.quando": "When something behaves differently from yesterday.",
  "settings.vuln.apre.history.chi": "Anyone who can see the configuration.",
  "settings.vuln.level.title": "How strict to be",
  "settings.vuln.level.strict": "Cautious",
  "settings.vuln.level.strictText": "Short deadlines, and a second person for high and critical problems.",
  "settings.vuln.level.balanced": "Balanced",
  "settings.vuln.level.balancedText": "Reasonable deadlines, and a second person for critical problems only.",
  "settings.vuln.level.basic": "Basic",
  "settings.vuln.level.basicText": "Long deadlines, one person is enough. A place to start.",
  "settings.vuln.level.hint": "Choosing a level changes the days and the rules below. Nothing applies until you save.",
  "settings.vuln.level.custom":
    "The current rules are custom. Choosing a level replaces them; nothing applies until you save.",
  "settings.vuln.exploited.label": "Problems already used in attacks: fix within",
  "settings.vuln.exploited.hint":
    "From when it is known. Empty: the days in the table apply. If the table gives an earlier date, that one applies.",
  "settings.vuln.secret.label": "Secrets in the code that still work: revoke within",
  "settings.vuln.secret.hint": "From when it is known that they work. Empty: the days in the table apply.",
  "settings.vuln.secret.waiver": "A secret that still works can be accepted as a risk",
  "settings.vuln.secret.waiverHint": "Off: nobody can ask for an exception while the secret works, it must be revoked.",
  "settings.vuln.lists.label": "Regia checks on its own which problems are used in real attacks",
  "settings.vuln.lists.hint":
    "Several times a day it reads the public lists of problems used in attacks and of those likely to become so. If one affects your applications it goes to the top and whoever is responsible is told. It downloads the whole lists: nothing about you goes out.",
  "settings.vuln.lists.first": "The first reading starts in a few minutes.",
  "settings.vuln.lists.read": "Last read {date}: {entries} problems on the list.",
  "settings.vuln.lists.problem.network": "The list cannot be reached: Regia's network does not get to the site.",
  "settings.vuln.lists.problem.answer": "The list's site did not answer as it should.",
  "settings.vuln.lists.problem.content": "The list arrived incomplete or damaged, so we did not use it.",
  "settings.vuln.lists.retry": "Regia tries again every hour.",
  "settings.vuln.second.label": "Saying a problem does not count",
  "settings.vuln.second.off": "One person is enough",
  "settings.vuln.second.critical": "A second person is needed for critical problems",
  "settings.vuln.second.high": "A second person is needed for critical and high problems",
  "settings.vuln.second.hint":
    "Applies to “does not affect us” and “false positive”, and to every problem already used in attacks. Until it is confirmed the problem stays open. Applies to what is declared from when you save.",
} satisfies Translation<typeof it>;

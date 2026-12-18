// Traduzione inglese di it/adherence-observed.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "adherence.osservata.titolo": "What the pipelines do today",
  "adherence.osservata.help_without_policy":
    "No policy is needed to see this: these are the checks the pipelines sent to Regia in the last 90 days, service by service, with the run that reported them.",
  "adherence.osservata.help_with_policy":
    "The checks the pipelines sent to Regia in the last 90 days, service by service, including those the policy does not ask for.",
  "adherence.osservata.show": "Show what the pipelines do today",
  "adherence.osservata.crea": "Create the policy from what I see",
  "adherence.osservata.aggiorna": "Propose the policy from what I see",
  "adherence.osservata.create_help":
    "Opens the policy editor already filled in: every check that runs is set to warn, or block if a pipeline declares it blocking; what does not run is off. You choose what blocks, look at the preview and save.",
  "adherence.osservata.refresh_help":
    "Opens the editor with the saved policy plus the running checks the policy does not know, and turns on the ones that are off but run. Nothing is lowered; you save after the preview.",
  "adherence.osservata.only_who_configures": "Only who configures DevSecOps can create the policy.",
  "adherence.osservata.no_data":
    "No pipeline sends data to Regia yet: no check results, vulnerability analyses, SBOMs or releases.",
  "adherence.osservata.silent": {
    one: "{count} service never sent anything:",
    other: "{count} services never sent anything:",
  },
  "adherence.osservata.truncated": "List limited to the first 400 services.",
  "adherence.osservata.controlli": "Checks that run",
  "adherence.osservata.services_n": { one: "{count} service", other: "{count} services" },
  "adherence.osservata.blocking_n": { one: "{count} blocking", other: "{count} blocking" },
  "adherence.osservata.sconosciuto": "new to the catalog",
  "adherence.osservata.no_control": "No check results in the last 90 days.",
  "adherence.osservata.last_run": "last run {quando}",
  "adherence.osservata.executions": { one: "{count} run in 90 days", other: "{count} runs in 90 days" },
  "adherence.osservata.esito.passed": "passed",
  "adherence.osservata.esito.failed": "failed",
  "adherence.osservata.esito.skipped": "skipped",
  "adherence.osservata.esito.not_run": "not run",
  "adherence.osservata.verdetto.passed": "passed",
  "adherence.osservata.verdetto.failed": "failed",
  "adherence.osservata.mode_not_declared": "mode not declared",
  "adherence.osservata.from_execution": "from run {run}",
  "adherence.osservata.from_execution_ref": "from run {run} on {ref}",
  "adherence.osservata.open_execution": "run",
  "adherence.osservata.how_it_arrives": 'arrives as "{nome}"',
  "adherence.osservata.analisi": "Vulnerability analysis",
  "adherence.osservata.value_analysis": "{versione}, {quando} ({scanner})",
  "adherence.osservata.sbom": "SBOM",
  "adherence.osservata.sbom_value": "{versione}, {quando} ({formato})",
  "adherence.osservata.rilascio": "Last release",
  "adherence.osservata.release_value": "{versione} in {ambiente}, {quando}",
  "adherence.osservata.mai": "never",
  "adherence.osservata.separately":
    "Vulnerability analyses, SBOMs and releases arrive separately, not as checks: the policy looks at the checks.",
  "adherence.osservata.prefilled":
    "Policy prefilled from what the pipelines do today: choose what blocks, look at the preview and save.",
  "adherence.osservata.nota": "Created from what the pipelines do",
  "adherence.guida.titolo": "What this page is for",
  "adherence.guida.cosa":
    "Here you set which checks every pipeline must run (tests, code quality, vulnerability analysis…) and see, service by service, who runs them and who does not. Regia runs no builds or scans: it reads the results the pipelines send.",
  "adherence.guida.passo1":
    "Look at the table below: it is what the pipelines already do today, with nothing configured.",
  "adherence.guida.passo2":
    "Create the policy: choose which checks are mandatory and which block a release, also differently for the most critical applications.",
  "adherence.guida.passo3":
    "Come back here: every application shows as compliant, partial or out of policy, with the list of what is missing and the pull request to fix it.",
  "adherence.family.build": "Build",
  "adherence.family.test": "Tests",
  "adherence.family.quality": "Code quality",
  "adherence.family.vuln": "Vulnerabilities",
  "adherence.family.sbom": "SBOM",
  "adherence.family.deploy": "Release and deploy",
  "adherence.family.updates": "Updates",
  "adherence.family.other": "Other jobs",
  "adherence.matrice.servizio": "Service",
  "adherence.matrice.ultima": "Last run",
  "adherence.matrice.never_run": "none in 90 days",
  "adherence.matrice.si": "present and passed",
  "adherence.matrice.nessuno": "the pipeline does not report it",
  "adherence.matrice.from_data": "the data reached Regia (analysis, SBOM or release)",
  "adherence.matrice.controls_n": { one: "{count} check", other: "{count} checks" },
  "adherence.matrice.manca": "Not reported: {elenco}",
  "adherence.matrice.legenda":
    "✓ the pipeline runs it and it passed · ✕ the last result failed · “skipped” it exists but did not run · — the pipeline does not report it. Columns group jobs by what they do, read from the name; for Vulnerabilities, SBOM and Release the data that reached Regia counts too.",
  "adherence.dettaglio.titolo": "Detail",
  "adherence.names.titolo": {
    one: "All jobs reported by the pipelines ({count})",
    other: "All jobs reported by the pipelines ({count})",
  },
  "adherence.names.aiuto":
    "The names as the pipelines send them, grouped by what they do. Variants of the same job (for example the versions of a matrix) count as one entry.",
  "adherence.names.variants": { one: "{count} variant", other: "{count} variants" },
  "adherence.names.of_catalog": "policy check",
} satisfies Source;

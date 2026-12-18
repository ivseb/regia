// Traduzione inglese di it/adherence-observed.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "adherence.osservata.titolo": "What the pipelines do today",
  "adherence.osservata.aiuto_senza_politica":
    "No policy is needed to see this: these are the checks the pipelines sent to Regia in the last 90 days, service by service, with the run that reported them.",
  "adherence.osservata.aiuto_con_politica":
    "The checks the pipelines sent to Regia in the last 90 days, service by service, including those the policy does not ask for.",
  "adherence.osservata.mostra": "Show what the pipelines do today",
  "adherence.osservata.crea": "Create the policy from what I see",
  "adherence.osservata.aggiorna": "Propose the policy from what I see",
  "adherence.osservata.crea_aiuto":
    "Opens the policy editor already filled in: every check that runs is set to warn, or block if a pipeline declares it blocking; what does not run is off. You choose what blocks, look at the preview and save.",
  "adherence.osservata.aggiorna_aiuto":
    "Opens the editor with the saved policy plus the running checks the policy does not know, and turns on the ones that are off but run. Nothing is lowered; you save after the preview.",
  "adherence.osservata.solo_chi_configura": "Only who configures DevSecOps can create the policy.",
  "adherence.osservata.nessun_dato":
    "No pipeline sends data to Regia yet: no check results, vulnerability analyses, SBOMs or releases.",
  "adherence.osservata.silenziosi": {
    one: "{count} service never sent anything:",
    other: "{count} services never sent anything:",
  },
  "adherence.osservata.troncato": "List limited to the first 400 services.",
  "adherence.osservata.controlli": "Checks that run",
  "adherence.osservata.servizi_n": { one: "{count} service", other: "{count} services" },
  "adherence.osservata.bloccante_n": { one: "{count} blocking", other: "{count} blocking" },
  "adherence.osservata.sconosciuto": "new to the catalog",
  "adherence.osservata.nessun_controllo": "No check results in the last 90 days.",
  "adherence.osservata.ultima_esecuzione": "last run {quando}",
  "adherence.osservata.esecuzioni": { one: "{count} run in 90 days", other: "{count} runs in 90 days" },
  "adherence.osservata.esito.passed": "passed",
  "adherence.osservata.esito.failed": "failed",
  "adherence.osservata.esito.skipped": "skipped",
  "adherence.osservata.esito.not_run": "not run",
  "adherence.osservata.verdetto.passed": "passed",
  "adherence.osservata.verdetto.failed": "failed",
  "adherence.osservata.modo_non_dichiarato": "mode not declared",
  "adherence.osservata.da_esecuzione": "from run {run}",
  "adherence.osservata.da_esecuzione_ref": "from run {run} on {ref}",
  "adherence.osservata.apri_esecuzione": "run",
  "adherence.osservata.come_arriva": 'arrives as "{nome}"',
  "adherence.osservata.analisi": "Vulnerability analysis",
  "adherence.osservata.analisi_valore": "{versione}, {quando} ({scanner})",
  "adherence.osservata.sbom": "SBOM",
  "adherence.osservata.sbom_valore": "{versione}, {quando} ({formato})",
  "adherence.osservata.rilascio": "Last release",
  "adherence.osservata.rilascio_valore": "{versione} in {ambiente}, {quando}",
  "adherence.osservata.mai": "never",
  "adherence.osservata.a_parte":
    "Vulnerability analyses, SBOMs and releases arrive separately, not as checks: the policy looks at the checks.",
  "adherence.osservata.precompilata":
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
  "adherence.famiglia.build": "Build",
  "adherence.famiglia.test": "Tests",
  "adherence.famiglia.quality": "Code quality",
  "adherence.famiglia.vuln": "Vulnerabilities",
  "adherence.famiglia.sbom": "SBOM",
  "adherence.famiglia.deploy": "Release and deploy",
  "adherence.famiglia.updates": "Updates",
  "adherence.famiglia.other": "Other jobs",
  "adherence.matrice.servizio": "Service",
  "adherence.matrice.ultima": "Last run",
  "adherence.matrice.mai_eseguita": "none in 90 days",
  "adherence.matrice.si": "present and passed",
  "adherence.matrice.nessuno": "the pipeline does not report it",
  "adherence.matrice.da_dato": "the data reached Regia (analysis, SBOM or release)",
  "adherence.matrice.controlli_n": { one: "{count} check", other: "{count} checks" },
  "adherence.matrice.manca": "Not reported: {elenco}",
  "adherence.matrice.legenda":
    "✓ the pipeline runs it and it passed · ✕ the last result failed · “skipped” it exists but did not run · — the pipeline does not report it. Columns group jobs by what they do, read from the name; for Vulnerabilities, SBOM and Release the data that reached Regia counts too.",
  "adherence.dettaglio.titolo": "Detail",
  "adherence.nomi.titolo": {
    one: "All jobs reported by the pipelines ({count})",
    other: "All jobs reported by the pipelines ({count})",
  },
  "adherence.nomi.aiuto":
    "The names as the pipelines send them, grouped by what they do. Variants of the same job (for example the versions of a matrix) count as one entry.",
  "adherence.nomi.varianti": { one: "{count} variant", other: "{count} variants" },
  "adherence.nomi.del_catalogo": "policy check",
} satisfies Source;

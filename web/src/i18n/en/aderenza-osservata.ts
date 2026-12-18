// Pipeline adherence (/devsecops/aderenza, web/src/pages/PipelineAdherence.tsx): what the
// pipelines do today, even without a policy, and the policy prefilled from what is seen (read by
// the editor in web/src/pages/PipelinePolicy.tsx).
import type { Source } from "../types";

export default {
  "aderenza.osservata.titolo": "What the pipelines do today",
  "aderenza.osservata.aiuto_senza_politica":
    "No policy is needed to see this: these are the checks the pipelines sent to Regia in the last 90 days, service by service, with the run that reported them.",
  "aderenza.osservata.aiuto_con_politica":
    "The checks the pipelines sent to Regia in the last 90 days, service by service, including those the policy does not ask for.",
  "aderenza.osservata.mostra": "Show what the pipelines do today",
  "aderenza.osservata.crea": "Create the policy from what I see",
  "aderenza.osservata.aggiorna": "Propose the policy from what I see",
  "aderenza.osservata.crea_aiuto":
    "Opens the policy editor already filled in: every check that runs is set to warn, or block if a pipeline declares it blocking; what does not run is off. You choose what blocks, look at the preview and save.",
  "aderenza.osservata.aggiorna_aiuto":
    "Opens the editor with the saved policy plus the running checks the policy does not know, and turns on the ones that are off but run. Nothing is lowered; you save after the preview.",
  "aderenza.osservata.solo_chi_configura": "Only who configures DevSecOps can create the policy.",
  "aderenza.osservata.nessun_dato":
    "No pipeline sends data to Regia yet: no check results, vulnerability analyses, SBOMs or releases.",
  "aderenza.osservata.silenziosi": {
    one: "{count} service never sent anything:",
    other: "{count} services never sent anything:",
  },
  "aderenza.osservata.troncato": "List limited to the first 400 services.",
  "aderenza.osservata.controlli": "Checks that run",
  "aderenza.osservata.servizi_n": { one: "{count} service", other: "{count} services" },
  "aderenza.osservata.bloccante_n": { one: "{count} blocking", other: "{count} blocking" },
  "aderenza.osservata.sconosciuto": "new to the catalog",
  "aderenza.osservata.nessun_controllo": "No check results in the last 90 days.",
  "aderenza.osservata.ultima_esecuzione": "last run {quando}",
  "aderenza.osservata.esecuzioni": { one: "{count} run in 90 days", other: "{count} runs in 90 days" },
  "aderenza.osservata.esito.passed": "passed",
  "aderenza.osservata.esito.failed": "failed",
  "aderenza.osservata.esito.skipped": "skipped",
  "aderenza.osservata.esito.not_run": "not run",
  "aderenza.osservata.verdetto.passed": "passed",
  "aderenza.osservata.verdetto.failed": "failed",
  "aderenza.osservata.modo_non_dichiarato": "mode not declared",
  "aderenza.osservata.da_esecuzione": "from run {run}",
  "aderenza.osservata.da_esecuzione_ref": "from run {run} on {ref}",
  "aderenza.osservata.apri_esecuzione": "run",
  "aderenza.osservata.come_arriva": 'arrives as "{nome}"',
  "aderenza.osservata.analisi": "Vulnerability analysis",
  "aderenza.osservata.analisi_valore": "{versione}, {quando} ({scanner})",
  "aderenza.osservata.sbom": "SBOM",
  "aderenza.osservata.sbom_valore": "{versione}, {quando} ({formato})",
  "aderenza.osservata.rilascio": "Last release",
  "aderenza.osservata.rilascio_valore": "{versione} in {ambiente}, {quando}",
  "aderenza.osservata.mai": "never",
  "aderenza.osservata.a_parte":
    "Vulnerability analyses, SBOMs and releases arrive separately, not as checks: the policy looks at the checks.",
  "aderenza.osservata.precompilata":
    "Policy prefilled from what the pipelines do today: choose what blocks, look at the preview and save.",
  "aderenza.osservata.nota": "Created from what the pipelines do",
  "aderenza.guida.titolo": "What this page is for",
  "aderenza.guida.cosa":
    "Here you set which checks every pipeline must run (tests, code quality, vulnerability analysis…) and see, service by service, who runs them and who does not. Regia runs no builds or scans: it reads the results the pipelines send.",
  "aderenza.guida.passo1":
    "Look at the table below: it is what the pipelines already do today, with nothing configured.",
  "aderenza.guida.passo2":
    "Create the policy: choose which checks are mandatory and which block a release, also differently for the most critical applications.",
  "aderenza.guida.passo3":
    "Come back here: every application shows as compliant, partial or out of policy, with the list of what is missing and the pull request to fix it.",
  "aderenza.famiglia.build": "Build",
  "aderenza.famiglia.test": "Tests",
  "aderenza.famiglia.quality": "Code quality",
  "aderenza.famiglia.vuln": "Vulnerabilities",
  "aderenza.famiglia.sbom": "SBOM",
  "aderenza.famiglia.deploy": "Release and deploy",
  "aderenza.famiglia.updates": "Updates",
  "aderenza.famiglia.other": "Other jobs",
  "aderenza.matrice.servizio": "Service",
  "aderenza.matrice.ultima": "Last run",
  "aderenza.matrice.mai_eseguita": "none in 90 days",
  "aderenza.matrice.si": "present and passed",
  "aderenza.matrice.nessuno": "the pipeline does not report it",
  "aderenza.matrice.da_dato": "the data reached Regia (analysis, SBOM or release)",
  "aderenza.matrice.controlli_n": { one: "{count} check", other: "{count} checks" },
  "aderenza.matrice.manca": "Not reported: {elenco}",
  "aderenza.matrice.legenda":
    "✓ the pipeline runs it and it passed · ✕ the last result failed · “skipped” it exists but did not run · — the pipeline does not report it. Columns group jobs by what they do, read from the name; for Vulnerabilities, SBOM and Release the data that reached Regia counts too.",
  "aderenza.dettaglio.titolo": "Detail",
  "aderenza.nomi.titolo": {
    one: "All jobs reported by the pipelines ({count})",
    other: "All jobs reported by the pipelines ({count})",
  },
  "aderenza.nomi.aiuto":
    "The names as the pipelines send them, grouped by what they do. Variants of the same job (for example the versions of a matrix) count as one entry.",
  "aderenza.nomi.varianti": { one: "{count} variant", other: "{count} variants" },
  "aderenza.nomi.del_catalogo": "policy check",
} satisfies Source;

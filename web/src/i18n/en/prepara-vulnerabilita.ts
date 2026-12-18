// "Get vulnerabilities ready" (pages/vulnerabilities/Prepare.tsx; internal/modules/devsecops/prepare.go):
// the per-application checklist of what Regia needs to see and govern vulnerabilities.
import type { Translation } from "../types";
import type it from "../it/prepara-vulnerabilita";

export default {
  "prepara.completati": "Completed steps · {n} of {total}",
  "prepara.visibili": "Applications shown · {shown} of {total}",
  "prepara.link": "Get vulnerabilities ready",
  "prepara.titolo": "Get vulnerabilities ready",
  "prepara.intro":
    "Scan submissions work independently of connectors. The five checks for each application also cover repository access and automated actions. Both are optional.",
  "prepara.torna": "Back to vulnerabilities",
  "prepara.configurazione": "Vulnerability rules",
  "prepara.indice.d":
    "Application by application, what is missing for Regia to see and govern vulnerabilities, and where to do it.",
  "prepara.indice.k": "vulnerabilities sbom scan repository github gitea gitlab renovate actions ci",
  "prepara.cosaFare": "Get the applications' vulnerabilities into Regia",
  "prepara.cosaFare.h":
    "“Get vulnerabilities ready” tells you, application by application, the missing step and takes you where it is done.",
  "prepara.config.spiega":
    'Not sure where to start? The "Get vulnerabilities ready" page tells you, application by application, what is missing and where to do it.',

  "prepara.riepilogo.titolo": "Summary",
  "prepara.riepilogo.pronte": {
    one: "{ready} of {count} application is ready",
    other: "{ready} of {count} applications are ready",
  },
  "prepara.riepilogo.manca": {
    one: 'The step missing most often: "{step}" ({count} application)',
    other: 'The step missing most often: "{step}" ({count} applications)',
  },
  "prepara.riepilogo.tutto_fatto": "Nothing is missing: every application is ready.",
  "prepara.troncato": "Only the first {max} applications are shown: filter by team to see the others.",

  "prepara.filtri": "Filters",
  "prepara.filtro.team": "Team",
  "prepara.filtro.tutti": "All teams",
  "prepara.filtro.senza_team": "No team",
  "prepara.filtro.da_fare": "Only those with something to do",
  "prepara.vuoto":
    "No applications have mapped services yet. Send the first data from the pipeline and map the service to the catalog later.",
  "prepara.vuoto_filtro": "No application matches these filters.",
  "prepara.collega_github": "Connect GitHub",
  "prepara.collega_gitea": "Connect Gitea",
  "prepara.collega_gitlab": "Connect GitLab",

  "prepara.pronta": "Ready",
  "prepara.prossimo": "Next step: {step}",
  "prepara.senza_team": "no team",
  "prepara.servizi": { one: "{count} service", other: "{count} services" },
  "prepara.nel_servizio": "In the service {service}.",
  "prepara.passi": "Steps for {app}",

  "prepara.stato.done": "Done",
  "prepara.stato.todo": "To do",
  "prepara.stato.na": "Not needed yet",

  "prepara.passo.connected": "Repository connected",
  "prepara.passo.release_scan": "SBOM and scan at release",
  "prepara.passo.weekly_scan": "Weekly scan",
  "prepara.passo.actions": "Allowed actions approved",
  "prepara.passo.renovate": "Automatic updates follow the policy",

  "prepara.serve.connected":
    "What it is for: Regia reads releases and pipeline output from the repository, and knows which application it belongs to.",
  "prepara.serve.release_scan":
    "What it is for: at every release the pipeline publishes the list of components (SBOM) and the vulnerability scan, so Regia knows what is in production.",
  "prepara.serve.weekly_scan":
    "What it is for: new vulnerabilities are discovered after the release. A weekly scan of the production version brings them into Regia without waiting for the next release.",
  "prepara.serve.actions":
    'What it is for: from a vulnerability you can ask to "Rerun the analysis" or "Prepare the fix", and Regia starts them in CI, never in production.',
  "prepara.serve.renovate":
    "What it is for: the dependency update bot follows the rules agreed for everyone (how long to wait before updating, what merges on its own).",

  "prepara.motivo.connected.confirmed": "The repository {repo} is connected and confirmed.",
  "prepara.motivo.connected.not_confirmed":
    "The integration sees the repository {repo}, but nobody has confirmed which application it belongs to yet.",
  "prepara.motivo.connected.not_found": "No integration sees this service's repository.",
  "prepara.motivo.connected.no_integration": "There is no GitHub, Gitea or GitLab integration yet.",
  "prepara.motivo.release_scan.received": "Regia has received the SBOM and scan of a release.",
  "prepara.motivo.release_scan.profile_ready":
    "The pipeline profile already reads the SBOM and scan from the release: they will arrive with the next release.",
  "prepara.motivo.release_scan.pipeline_missing":
    "The pipeline does not publish the SBOM and scan with the release yet.",
  "prepara.motivo.weekly_scan.recent": "The last weekly scan is from {day}.",
  "prepara.motivo.weekly_scan.stale": "The last weekly scan is from {day}: more than {days} days ago.",
  "prepara.motivo.weekly_scan.never": "So far only the scans taken at release have arrived.",
  "prepara.motivo.weekly_scan.no_scan": "No scan has arrived yet, neither at release nor weekly.",
  "prepara.motivo.actions.ready": "Both actions are ready.",
  "prepara.motivo.actions.none": "The catalog still lacks {azioni} for this service.",
  "prepara.motivo.actions.e": " and ",
  "prepara.motivo.actions.gia_pronta": "{azioni} is already ready: only the other one is missing.",
  "prepara.motivo.actions.read_only":
    'For {azioni} Regia can only read: the credential to start runs is missing (on GitHub it is the "Regia (actions)" App).',
  "prepara.motivo.actions.unapproved": "Security has not approved the workflow file of {azioni} yet.",
  "prepara.motivo.actions.blocked": "The workflow file of {azioni} has changed: security has to approve it again.",
  "prepara.motivo.actions.needs_repository": "The service's repository comes first.",
  "prepara.motivo.renovate.aligned": "The repository's Renovate file follows the policy.",
  "prepara.motivo.renovate.unknown": "Regia has not read the repository's Renovate file yet.",
  "prepara.motivo.renovate.missing": "Regia read the repository on {read}: there is no Renovate file.",
  "prepara.motivo.renovate.dependabot":
    "Dependabot pull requests come from the repository: it uses Dependabot for updates.",
  "prepara.motivo.renovate.different": "The repository's Renovate file differs from the policy.",
  "prepara.motivo.renovate.invalid": "The repository's Renovate file cannot be read.",
  "prepara.motivo.renovate.needs_repository": "The service's repository comes first.",

  "prepara.azione.collega_repository": "Connect the repository",
  "prepara.azione.collega_su": "Connect the repository on {name}",
  "prepara.azione.pipeline": "Propose the pipeline change",
  "prepara.azione.token": "Create the CI token",
  "prepara.azione.azioni": "Set up allowed actions",
  "prepara.azione.renovate": "Open the service's updates",
  "prepara.chiedi.connected": "Connecting repositories is up to an administrator.",
  "prepara.chiedi.release_scan": "Proposing the pipeline change is up to whoever configures DevSecOps.",
  "prepara.chiedi.weekly_scan":
    "The CI token is created by someone allowed to send data to Regia (devsecops.write permission).",
  "prepara.chiedi.actions": "Approving allowed actions is up to security.",

  "prepara.tecnici": "Technical details",
  "prepara.tec.integrazione": "Integration",
  "prepara.tec.repository": "Repository",
  "prepara.tec.associazione": "Mapping",
  "prepara.tec.profilo": "Pipeline profile",
  "prepara.tec.profilo_nessuno": "none",
  "prepara.tec.legge": "Reads from the release",
  "prepara.tec.legge_sbom": "SBOM",
  "prepara.tec.legge_scansione": "scan",
  "prepara.tec.legge_niente": "nothing",
  "prepara.tec.ultimo_rilascio": "Last release",
  "prepara.tec.ricevuti": "At release",
  "prepara.tec.ultima_scansione": "Last scan",
  "prepara.tec.ultima_periodica": "Last periodic scan",
  "prepara.tec.rescan": "Rerun the analysis",
  "prepara.tec.prepare_fix": "Prepare the fix",
  "prepara.tec.renovate": "Renovate comparison",
  "prepara.tec.pull_request": "Pull request",
  "prepara.tec.letto": "Last read of the repository",
  "prepara.tec.dependabot": "Dependabot pull requests",
  "prepara.tec.pull_request_si": "opened by the connector",
  "prepara.tec.pull_request_no": "the file is copied by hand",
  "prepara.tec.si": "yes",
  "prepara.tec.no": "no",
  "prepara.tec.mai": "never",
  "prepara.tec.periodica_spiega":
    "A scan counts as weekly when it was taken more than 12 hours after the release of the same version.",

  "prepara.per_servizio": "Detail by service",
  "prepara.col.applicazione": "Application",
  "prepara.stato_breve.done": "done",
  "prepara.stato_breve.todo": "to do",
  "prepara.stato_breve.na": "not needed",
  "prepara.apri_passi": "show the steps",
  "prepara.chiudi_passi": "hide the steps",
  "prepara.col.servizio": "Service",

  "prepara.pezzo.titolo": "The snippet to paste into your pipeline",
  "prepara.pezzo.intro":
    "The same command (regia-ci scan) sends SBOM and vulnerabilities to Regia: it works both at release and for the weekly scan, whose schedule is up to your CI (for example every Monday).",
  "prepara.pezzo.sistema": "CI system",
  "prepara.pezzo.sistema.altro": "Other (with Docker)",
  "prepara.pezzo.sistema.curl": "curl and jq",
  "prepara.pezzo.copia": "Copy",
  "prepara.pezzo.copiato": "Copied to the clipboard",
  "prepara.pezzo.non_provato":
    "Written following the {sistema} documentation: if something does not add up, “regia-ci info” tells you what it recognised.",
  "prepara.pezzo.token":
    "Create the token from Profile → API tokens, with the “Send pipeline data” permission: store it in your system's REGIA_TOKEN secret, never in the file.",
  "prepara.pezzo.guida": "The full pipeline guide",
} satisfies Translation<typeof it>;

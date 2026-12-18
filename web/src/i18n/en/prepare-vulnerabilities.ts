// Traduzione inglese di it/prepare-vulnerabilities.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/prepare-vulnerabilities";

export default {
  "prepare.completati": "Completed steps · {n} of {total}",
  "prepare.visibili": "Applications shown · {shown} of {total}",
  "prepare.link": "Get vulnerabilities ready",
  "prepare.titolo": "Get vulnerabilities ready",
  "prepare.intro":
    "Scan submissions work independently of connectors. The five checks for each application also cover repository access and automated actions. Both are optional.",
  "prepare.torna": "Back to vulnerabilities",
  "prepare.configurazione": "Vulnerability rules",
  "prepare.indice.d":
    "Application by application, what is missing for Regia to see and govern vulnerabilities, and where to do it.",
  "prepare.indice.k": "vulnerabilities sbom scan repository github gitea gitlab renovate actions ci",
  "prepare.cosaFare": "Get the applications' vulnerabilities into Regia",
  "prepare.cosaFare.h":
    "“Get vulnerabilities ready” tells you, application by application, the missing step and takes you where it is done.",
  "prepare.config.spiega":
    'Not sure where to start? The "Get vulnerabilities ready" page tells you, application by application, what is missing and where to do it.',

  "prepare.riepilogo.titolo": "Summary",
  "prepare.riepilogo.pronte": {
    one: "{ready} of {count} application is ready",
    other: "{ready} of {count} applications are ready",
  },
  "prepare.riepilogo.manca": {
    one: 'The step missing most often: "{step}" ({count} application)',
    other: 'The step missing most often: "{step}" ({count} applications)',
  },
  "prepare.riepilogo.tutto_fatto": "Nothing is missing: every application is ready.",
  "prepare.troncato": "Only the first {max} applications are shown: filter by team to see the others.",

  "prepare.filtri": "Filters",
  "prepare.filtro.team": "Team",
  "prepare.filtro.tutti": "All teams",
  "prepare.filtro.senza_team": "No team",
  "prepare.filtro.da_fare": "Only those with something to do",
  "prepare.vuoto":
    "No applications have mapped services yet. Send the first data from the pipeline and map the service to the catalog later.",
  "prepare.vuoto_filtro": "No application matches these filters.",
  "prepare.collega_github": "Connect GitHub",
  "prepare.collega_gitea": "Connect Gitea",
  "prepare.collega_gitlab": "Connect GitLab",

  "prepare.pronta": "Ready",
  "prepare.prossimo": "Next step: {step}",
  "prepare.senza_team": "no team",
  "prepare.servizi": { one: "{count} service", other: "{count} services" },
  "prepare.nel_servizio": "In the service {service}.",
  "prepare.passi": "Steps for {app}",

  "prepare.stato.done": "Done",
  "prepare.stato.todo": "To do",
  "prepare.stato.na": "Not needed yet",

  "prepare.passo.connected": "Repository connected",
  "prepare.passo.release_scan": "SBOM and scan at release",
  "prepare.passo.weekly_scan": "Weekly scan",
  "prepare.passo.actions": "Allowed actions approved",
  "prepare.passo.renovate": "Automatic updates follow the policy",

  "prepare.serve.connected":
    "What it is for: Regia reads releases and pipeline output from the repository, and knows which application it belongs to.",
  "prepare.serve.release_scan":
    "What it is for: at every release the pipeline publishes the list of components (SBOM) and the vulnerability scan, so Regia knows what is in production.",
  "prepare.serve.weekly_scan":
    "What it is for: new vulnerabilities are discovered after the release. A weekly scan of the production version brings them into Regia without waiting for the next release.",
  "prepare.serve.actions":
    'What it is for: from a vulnerability you can ask to "Rerun the analysis" or "Prepare the fix", and Regia starts them in CI, never in production.',
  "prepare.serve.renovate":
    "What it is for: the dependency update bot follows the rules agreed for everyone (how long to wait before updating, what merges on its own).",

  "prepare.motivo.connected.confirmed": "The repository {repo} is connected and confirmed.",
  "prepare.motivo.connected.not_confirmed":
    "The integration sees the repository {repo}, but nobody has confirmed which application it belongs to yet.",
  "prepare.motivo.connected.not_found": "No integration sees this service's repository.",
  "prepare.motivo.connected.no_integration": "There is no GitHub, Gitea or GitLab integration yet.",
  "prepare.motivo.release_scan.received": "Regia has received the SBOM and scan of a release.",
  "prepare.motivo.release_scan.profile_ready":
    "The pipeline profile already reads the SBOM and scan from the release: they will arrive with the next release.",
  "prepare.motivo.release_scan.pipeline_missing":
    "The pipeline does not publish the SBOM and scan with the release yet.",
  "prepare.motivo.weekly_scan.recent": "The last weekly scan is from {day}.",
  "prepare.motivo.weekly_scan.stale": "The last weekly scan is from {day}: more than {days} days ago.",
  "prepare.motivo.weekly_scan.never": "So far only the scans taken at release have arrived.",
  "prepare.motivo.weekly_scan.no_scan": "No scan has arrived yet, neither at release nor weekly.",
  "prepare.motivo.actions.ready": "Both actions are ready.",
  "prepare.motivo.actions.none": "The catalog still lacks {azioni} for this service.",
  "prepare.motivo.actions.e": " and ",
  "prepare.motivo.actions.gia_pronta": "{azioni} is already ready: only the other one is missing.",
  "prepare.motivo.actions.read_only":
    'For {azioni} Regia can only read: the credential to start runs is missing (on GitHub it is the "Regia (actions)" App).',
  "prepare.motivo.actions.unapproved": "Security has not approved the workflow file of {azioni} yet.",
  "prepare.motivo.actions.blocked": "The workflow file of {azioni} has changed: security has to approve it again.",
  "prepare.motivo.actions.needs_repository": "The service's repository comes first.",
  "prepare.motivo.renovate.aligned": "The repository's Renovate file follows the policy.",
  "prepare.motivo.renovate.unknown": "Regia has not read the repository's Renovate file yet.",
  "prepare.motivo.renovate.missing": "Regia read the repository on {read}: there is no Renovate file.",
  "prepare.motivo.renovate.dependabot":
    "Dependabot pull requests come from the repository: it uses Dependabot for updates.",
  "prepare.motivo.renovate.different": "The repository's Renovate file differs from the policy.",
  "prepare.motivo.renovate.invalid": "The repository's Renovate file cannot be read.",
  "prepare.motivo.renovate.needs_repository": "The service's repository comes first.",

  "prepare.azione.collega_repository": "Connect the repository",
  "prepare.azione.collega_su": "Connect the repository on {name}",
  "prepare.azione.pipeline": "Propose the pipeline change",
  "prepare.azione.token": "Create the CI token",
  "prepare.azione.azioni": "Set up allowed actions",
  "prepare.azione.renovate": "Open the service's updates",
  "prepare.chiedi.connected": "Connecting repositories is up to an administrator.",
  "prepare.chiedi.release_scan": "Proposing the pipeline change is up to whoever configures DevSecOps.",
  "prepare.chiedi.weekly_scan":
    "The CI token is created by someone allowed to send data to Regia (devsecops.write permission).",
  "prepare.chiedi.actions": "Approving allowed actions is up to security.",

  "prepare.tecnici": "Technical details",
  "prepare.tec.integrazione": "Integration",
  "prepare.tec.repository": "Repository",
  "prepare.tec.associazione": "Mapping",
  "prepare.tec.profilo": "Pipeline profile",
  "prepare.tec.profilo_nessuno": "none",
  "prepare.tec.legge": "Reads from the release",
  "prepare.tec.legge_sbom": "SBOM",
  "prepare.tec.legge_scansione": "scan",
  "prepare.tec.legge_niente": "nothing",
  "prepare.tec.ultimo_rilascio": "Last release",
  "prepare.tec.ricevuti": "At release",
  "prepare.tec.ultima_scansione": "Last scan",
  "prepare.tec.ultima_periodica": "Last periodic scan",
  "prepare.tec.rescan": "Rerun the analysis",
  "prepare.tec.prepare_fix": "Prepare the fix",
  "prepare.tec.renovate": "Renovate comparison",
  "prepare.tec.pull_request": "Pull request",
  "prepare.tec.letto": "Last read of the repository",
  "prepare.tec.dependabot": "Dependabot pull requests",
  "prepare.tec.pull_request_si": "opened by the connector",
  "prepare.tec.pull_request_no": "the file is copied by hand",
  "prepare.tec.si": "yes",
  "prepare.tec.no": "no",
  "prepare.tec.mai": "never",
  "prepare.tec.periodica_spiega":
    "A scan counts as weekly when it was taken more than 12 hours after the release of the same version.",

  "prepare.per_servizio": "Detail by service",
  "prepare.col.applicazione": "Application",
  "prepare.stato_breve.done": "done",
  "prepare.stato_breve.todo": "to do",
  "prepare.stato_breve.na": "not needed",
  "prepare.apri_passi": "show the steps",
  "prepare.chiudi_passi": "hide the steps",
  "prepare.col.servizio": "Service",

  "prepare.pezzo.titolo": "The snippet to paste into your pipeline",
  "prepare.pezzo.intro":
    "The same command (regia-ci scan) sends SBOM and vulnerabilities to Regia: it works both at release and for the weekly scan, whose schedule is up to your CI (for example every Monday).",
  "prepare.pezzo.sistema": "CI system",
  "prepare.pezzo.sistema.altro": "Other (with Docker)",
  "prepare.pezzo.sistema.curl": "curl and jq",
  "prepare.pezzo.copia": "Copy",
  "prepare.pezzo.copiato": "Copied to the clipboard",
  "prepare.pezzo.non_provato":
    "Written following the {sistema} documentation: if something does not add up, “regia-ci info” tells you what it recognised.",
  "prepare.pezzo.token":
    "Create the token from Profile → API tokens, with the “Send pipeline data” permission: store it in your system's REGIA_TOKEN secret, never in the file.",
  "prepare.pezzo.guida": "The full pipeline guide",
} satisfies Translation<typeof it>;

// Vulnerabilities, step 4: operations outside production (pages/vulnerabilities/Operations.tsx and
// AllowedActions.tsx; internal/modules/devsecops/ops.go and opsview.go).
import type { Source } from "../types";

export default {
  // The view and the history.
  "vulnerabilita.op.vista": "Operations",
  "vulnerabilita.op.elenco": "Operation history",
  "vulnerabilita.op.spiega":
    "The actions Regia started in CI on request: only those allowed by security, never in production. Every request stays here, including rejected or stopped ones.",
  "vulnerabilita.op.n_operazioni": { one: "{count} operation", other: "{count} operations" },
  "vulnerabilita.op.nessuna": "No operations with these filters.",
  "vulnerabilita.op.nessuna_mai":
    "No operations yet. This is the history of what Regia starts in the CI on request: «Run the analysis again» from the services table, «Prepare the fix» from a vulnerability.",
  "vulnerabilita.op.filtro.titolo": "Operation status",
  "vulnerabilita.op.filtro.all": "All",
  "vulnerabilita.op.filtro.active": "Running",
  "vulnerabilita.op.filtro.succeeded": "Succeeded",
  "vulnerabilita.op.filtro.failed": "Failed",
  "vulnerabilita.op.filtro.stopped": "Stopped",
  "vulnerabilita.op.filtro.tipo": "Action",
  "vulnerabilita.op.richiesta_il": "Requested on {day}",
  "vulnerabilita.op.chiusa_il": "closed on {day}",
  "vulnerabilita.op.apri_esecuzione": "Open the CI run",
  "vulnerabilita.op.senza_notizie": "(no news for hours)",

  // Action types.
  "vulnerabilita.op.tipo.rescan": "Run the scan again",
  "vulnerabilita.op.terze_parti": "Third-party software: it is fixed by updating the product.",
  "vulnerabilita.op.tipo.prepare_fix": "Prepare the fix",
  "vulnerabilita.op.tipo.renovate": "Updates with Renovate",
  "vulnerabilita.op.azione.aiuto.renovate":
    "Starts the repository workflow that acts on the Renovate dashboard, without Regia writing to the repository. It receives regia_operation (the OP-n code) and task: check (look for updates) or approve (open the pull request of an update waiting for approval), with update_branch, the Renovate branch.",
  "vulnerabilita.rnv.azione.cerca": "Look for updates",
  "vulnerabilita.rnv.azione.proposta": "Ask for the proposal",
  "vulnerabilita.rnv.azione.non_configurata":
    'This service has no "Updates with Renovate" action: set it up in Configuration → Vulnerabilities → Actions in the CI.',

  // Statuses and reasons.
  "vulnerabilita.op.stato.checking": "Checking",
  "vulnerabilita.op.stato.running": "Running",
  "vulnerabilita.op.stato.succeeded": "Succeeded",
  "vulnerabilita.op.stato.failed": "Failed",
  "vulnerabilita.op.stato.blocked": "Blocked",
  "vulnerabilita.op.stato.rejected": "Rejected",
  "vulnerabilita.op.motivo.production": "Towards production: that only goes through the release gate",
  "vulnerabilita.op.motivo.rate_service": "Too many requests for the service in an hour",
  "vulnerabilita.op.motivo.rate_tenant": "Too many requests for the organization in an hour",
  "vulnerabilita.op.motivo.sha_changed": "The workflow file has changed: it must be approved again",
  "vulnerabilita.op.motivo.engine_error": "CI did not accept the start",
  "vulnerabilita.op.motivo.ci": "The fixer reported a problem",
  "vulnerabilita.op.via.team": "by the team",
  "vulnerabilita.op.via.security": "by security",
  "vulnerabilita.op.via.supplier": "by the supplier",

  // The button and the confirmation.
  "vulnerabilita.op.spento.read_only": "Regia can only read here: the credential to start runs is missing.",
  "vulnerabilita.op.spento.unapproved": "Waiting for security to approve the action.",
  "vulnerabilita.op.spento.blocked": "The workflow file has changed: security must approve it again.",
  "vulnerabilita.op.spento.forbidden": "The application's team and security can start it.",
  "vulnerabilita.op.conferma.rescan": "Regia asks CI to run the scan of {service} again with the action “{action}”.",
  "vulnerabilita.op.conferma.prepare_fix":
    "Regia asks CI to prepare the fix on {service} with the action “{action}”. The fix arrives as a proposal to review and is judged like the others.",
  "vulnerabilita.op.conferma.fuori_produzione":
    "The action runs on the branch set by security and does not touch production. If the same request is already running, Regia does not start another one.",
  "vulnerabilita.op.conferma.in_corso":
    "{code} is already running: confirming brings it back without starting another one.",
  "vulnerabilita.op.conferma.vedi": "Open it",
  "vulnerabilita.op.conferma.ripetibile":
    "Request {code} has not reported for more than 6 hours: you can repeat it if you like. Until then an identical request does not start another one.",
  "vulnerabilita.op.gia_chiesta": "Already requested ({code}): wait for the outcome.",
  "vulnerabilita.op.ripetibile": "{code} has not reported for more than 6 hours: you can repeat it.",
  "vulnerabilita.op.conferma.avvia": "Start",
  "vulnerabilita.op.esito.avviata": "Request {code} started.",
  "vulnerabilita.op.esito.gia": "Already running: {code}.",

  // Technical details.
  "vulnerabilita.op.tech.titolo": "Technical details",
  "vulnerabilita.op.tech.action": "Action",
  "vulnerabilita.op.tech.engine": "Engine",
  "vulnerabilita.op.tech.environment": "Environment",
  "vulnerabilita.op.tech.sha": "File SHA",
  "vulnerabilita.op.tech.run_id": "Run",
  "vulnerabilita.op.tech.expected_ref": "Expected branch",
  "vulnerabilita.op.tech.detail": "Message",

  // Settings: allowed actions.
  "vulnerabilita.op.azioni.titolo": "Allowed actions",
  "vulnerabilita.op.azioni.spiega":
    "The only actions Regia can start in CI, outside production. For each one you set the workflow file and the branch; whoever asks only picks the service or the vulnerability. The file is approved by content: if it changes, the action stops until you approve it again.",
  "vulnerabilita.op.azioni.nessuna": "No allowed actions: Regia can only read here.",
  "vulnerabilita.op.azioni.aggiungi": "Add an action",
  "vulnerabilita.op.azioni.crea": "Create the action",
  "vulnerabilita.op.azioni.sola_lettura": "Allowed actions are managed by security.",
  "vulnerabilita.op.motore.simulated": "Simulated (demo only)",
  "vulnerabilita.op.azione.stato.ready": "Ready",
  "vulnerabilita.op.azione.stato.read_only": "Read only",
  "vulnerabilita.op.azione.stato.unapproved": "To approve",
  "vulnerabilita.op.azione.stato.blocked": "File changed",
  "vulnerabilita.op.azione.stato.disabled": "Off",
  "vulnerabilita.op.azione.spiega.ready": "It can start on the services where the file is one of the approved ones.",
  "vulnerabilita.op.azione.spiega.read_only": "The start credential is missing: Regia can only read here.",
  "vulnerabilita.op.azione.spiega.unapproved": "Check the files and approve the content: until then it does not start.",
  "vulnerabilita.op.azione.spiega.blocked": {
    one: "On {count} service the file has changed: the action is stopped there until you approve the new content.",
    other: "On {count} services the file has changed: the action is stopped there until you approve the new content.",
  },
  "vulnerabilita.op.azione.spiega.disabled": "Off: nobody can start it.",
  "vulnerabilita.op.azione.tipo": "Action",
  "vulnerabilita.op.azione.nome": "Name",
  "vulnerabilita.op.azione.motore": "Engine",
  "vulnerabilita.op.azione.integrazione": "Integration",
  "vulnerabilita.op.azione.file": "Workflow file",
  "vulnerabilita.op.azione.ramo": "Branch",
  "vulnerabilita.op.azione.credenziale": "Start credential",
  "vulnerabilita.op.azione.credenziale_si": "Set {when}",
  "vulnerabilita.op.azione.credenziale_no": "Not set",
  "vulnerabilita.op.azione.imposta_credenziale": "Start credential",
  "vulnerabilita.op.azione.sostituisci_credenziale": "Replace the start credential",
  "vulnerabilita.op.azione.credenziale_hint":
    "Separate from the read credential and only allowed to start runs: Regia keeps it encrypted and never shows it again.",
  "vulnerabilita.op.azione.togli_credenziale": "Remove the credential",
  "vulnerabilita.op.azione.approvati": "Approved contents",
  "vulnerabilita.op.azione.nessuno_approvato": "None.",
  "vulnerabilita.op.azione.togli": "remove",
  "vulnerabilita.op.azione.da_approvare": "Seen in the repositories and not approved",
  "vulnerabilita.op.azione.senza_file": "Repositories without the workflow file",
  "vulnerabilita.op.azione.senza_file_spiega":
    'These repositories have no {file} on branch {ramo}, or the integration cannot see the repository: the action cannot start there. This is not an error. If the service should have it, add the file as in the other repositories and then press "Check the files"; if the repository has no code to analyse (for example it only holds an already published site), nothing needs to be done.',
  "vulnerabilita.op.azione.non_letti": "Files Regia could not read",
  "vulnerabilita.op.azione.non_letti_spiega":
    'Usually an access problem: check in the integration that the repository is visible and the credential is valid, then press "Check the files".',
  "vulnerabilita.op.azione.approva": "Approve",
  "vulnerabilita.op.azione.nota": "Approval note (optional)",
  "vulnerabilita.op.azione.modifica": "Change",
  "vulnerabilita.op.azione.revisione": "Revision of the simulated file",
  "vulnerabilita.op.azione.revisione_hint":
    "Changing it is like changing the file: the action stops until you approve the new content.",
  "vulnerabilita.op.azione.salva": "Save",
  "vulnerabilita.op.azione.spegni": "Turn off",
  "vulnerabilita.op.azione.accendi": "Turn on",
  "vulnerabilita.op.azione.verifica": "Check the files",
  "vulnerabilita.op.azione.verifica_hint":
    "Reads the file in every repository and shows its content (the SHA) to approve.",

  // Settings: limits.
  "vulnerabilita.op.limiti.titolo": "Limits",
  "vulnerabilita.op.limiti.servizio": "Requests per hour per service",
  "vulnerabilita.op.limiti.servizio_hint": "Beyond this, the request is rejected with the reason.",
  "vulnerabilita.op.limiti.organizzazione": "Requests per hour for the organization",
  "vulnerabilita.op.limiti.organizzazione_hint": "All actions, on all services.",
  "vulnerabilita.op.limiti.finestra": "Minutes a success still counts",
  "vulnerabilita.op.limiti.finestra_hint":
    "Whoever asks for the same action within this time gets the successful one back.",
  "vulnerabilita.op.limiti.salva": "Save the limits",
  "vulnerabilita.op.limiti.salvati": "Limits saved.",
} satisfies Source;

import type { Source } from "../types";

export default {
  // Messaggi di validazione delle azioni pronte (internal/api/azioni_pronte*.go).
  "errors.validation.ready_action.draft_open":
    "Il processo ha una bozza non pubblicata: pubblicala o scartala, poi riprova.",
  "errors.validation.ready_action.no_version": "Il processo non ha ancora una versione pubblicata.",
  "errors.validation.ready_action.template_draft_open":
    "Il questionario ha una bozza non pubblicata: pubblicala o scartala, poi riprova.",
  "errors.validation.ready_action.template_no_version": "Il questionario non ha ancora una versione pubblicata.",
  "errors.validation.ready_action.question_choices": "Una domanda a scelta ha da 2 a 20 risposte possibili.",
  "errors.validation.ready_action.question_used":
    "Non si può togliere: «{label}» dipende da questa domanda. Cambia prima quella.",
  "errors.validation.ready_action.question_last":
    "È l'ultima domanda del questionario: un questionario ne ha almeno una.",
  "errors.validation.ready_action.draft_invalid": "La bozza non si può pubblicare: correggi i problemi elencati.",
  "errors.validation.ready_action.phase_unknown": "La fase «{phase}» non esiste nel processo.",
  "errors.validation.ready_action.field_no_step":
    "Nessun passaggio entra nella fase «{phase}»: il controllo non avrebbe effetto. Scegli un'altra fase.",
  "errors.validation.ready_action.back_same": "La fase di partenza e quella di arrivo sono la stessa.",
  "errors.validation.ready_action.back_exists": "Da «{from}» a «{to}» il passaggio c'è già.",
  "errors.validation.ready_action.regulation_exists": "La norma è già segnata come applicabile a «{app}».",

  // Errori della campagna di demand (internal/modules/demand/campaign*.go).
  "errors.validation.campagna.year_taken": "Per l'esercizio {year} c'è già una campagna.",
  "errors.validation.campagna.field_unknown":
    "Il campo «{field}» non esiste o ha più valori: scegline uno a valore singolo.",
  "errors.validation.campagna.phases_required": "Serve almeno una fase.",
  "errors.validation.campagna.phase_invalid":
    "Ogni fase ha una chiave (lettere minuscole, cifre, trattino basso) e un nome.",
  "errors.validation.campagna.phase_unknown": "La fase «{phase}» non esiste nella campagna.",
  "errors.validation.campagna.phase_dates": "La fine di una fase non può precedere il suo inizio.",
  "errors.validation.campagna.collect_dates":
    "Per limitare gli invii alla raccolta servono le sue date: scrivile nella fase di raccolta.",
  "errors.validation.campagna.proposal_decided":
    "Il budget di questa richiesta è già approvato: la proposta non cambia più.",
  "errors.validation.campagna.proposal_over":
    "Non si può dare più di quanto la richiesta chiede: per darle di più va cambiato il suo budget.",
  "errors.validation.campagna.closed":
    "La campagna è chiusa: non si modifica più. Per una nuova fotografia si scrive una nuova baseline.",
  "errors.validation.campagna.not_open": "La campagna non è ancora aperta.",
  "errors.validation.campagna.already_open": "La campagna è già aperta.",
  "errors.validation.campagna.close_too_early":
    "Si chiude dal consolidamento in poi: sposta le date delle fasi o chiedi a chi amministra l'organizzazione.",
  "errors.validation.campagna.early_reason": "Scrivi perché chiudi la campagna prima del consolidamento.",
  "errors.validation.campagna.not_closed": "La campagna non è chiusa.",
  "errors.validation.campagna.approval_pending": "La campagna aspetta già una decisione.",
  "errors.validation.campagna.approval_done": "La campagna è già approvata.",
  "errors.validation.campagna.approval_empty": "Nessuna richiesta è dentro: non c'è niente da approvare.",
  "errors.validation.campagna.approval_over": "È in «{state}»: non c'è più niente da avviare.",
  "errors.validation.campagna.approval_stopped": "È ferma in «{state}».",
  "errors.validation.campagna.approval_not_ready":
    "È ancora in «{state}»: portala avanti, per l'approvazione vale già quella della campagna.",
  "errors.validation.campagna.decider_finance":
    "Decide da sé, o sceglie una persona o un gruppo, solo chi segue la finanza. Scegli un organo.",
  "errors.validation.campagna.decider_fund": "Sui soldi di questo fondo decide il suo organo.",
  "errors.validation.campagna.reopen_pending": "La campagna aspetta una decisione: ritira prima quella richiesta.",
  "errors.validation.campagna.reopen_approved": "La campagna è già approvata: non si riapre.",
  "errors.validation.campagna.reopen_sent":
    "Ci sono budget già andati in approvazione: la campagna non si riapre più. Per cambiare un importo si corregge quel budget.",
  "errors.validation.campagna.reopen_reason": "Scrivi perché riapri la campagna.",
  "errors.validation.campagna.subgroup_without_group": "Per un sottogruppo serve anche il gruppo.",
  "errors.validation.campagna.not_a_request": "{key} non è una richiesta.",
  "errors.validation.campagna.meeting_required": "Scegli la seduta.",

  // Errori di Renovate governato e delle campagne (internal/modules/devsecops/remedy/renovate.go, campaigns.go;
  // internal/api/devsecops/devsecops_campaign.go, connectors/github/renovate.go).
  "errors.validation.devsecops.renovate_classes": "Indica giorni di stabilità e unione da sé per ogni criticità.",
  "errors.validation.devsecops.renovate_days": "I giorni di stabilità vanno da 0 a {max}.",
  "errors.validation.devsecops.renovate_automerge_critical":
    "Sulle applicazioni critiche nessun aggiornamento si unisce da sé.",
  "errors.validation.devsecops.renovate_timezone": "Fuso orario non valido (per esempio Europe/Rome).",
  "errors.validation.devsecops.renovate_config_too_big": "Il file di configurazione di Renovate è troppo grande.",
  "errors.validation.devsecops.updates_too_many": "Al massimo {max} aggiornamenti per invio.",
  "errors.validation.devsecops.update_ref":
    "Aggiornamento {item}: serve il riferimento (il ramo o il numero della pull request).",
  "errors.validation.devsecops.update_impact":
    "Aggiornamento {item}: i numeri dell'impatto devono stare tra 0 e {max}.",
  "errors.validation.devsecops.update_state":
    "Aggiornamento {item}: lo stato «{state}» non è valido (open o pending_approval).",
  "errors.validation.devsecops.recipe_strategy":
    "Strada non valida (lockfile, direct, parent, major, override, base_image, os_packages, remove).",
  "errors.validation.devsecops.recipe_parent": "Per una dipendenza indiretta indica il padre che la include.",
  "errors.validation.devsecops.campaign_subject": "Indica la CVE o il pacchetto vulnerabile.",
  "errors.validation.devsecops.campaign_due": "La scadenza va da oggi a un anno.",
  "errors.validation.devsecops.campaign_no_targets":
    "Nessun servizio ha questa vulnerabilità da correggere: non c'è niente da coordinare.",
  "errors.validation.devsecops.campaign_upstream": "Il servizio a monte non esiste.",
  "errors.validation.devsecops.campaign_closed": "La campagna è già chiusa.",
  "errors.validation.devsecops.campaign_close_note": {
    one: "{count} bersaglio non è ancora chiuso: spiega perché chiudi lo stesso.",
    other: "{count} bersagli non sono ancora chiusi: spiega perché chiudi lo stesso.",
  },
  "errors.renovate.no_connector":
    "Nessun connettore sa leggere o scrivere questo repository: copia il file e apri la pull request a mano.",
  "errors.renovate.aligned": "Il repository ha già questa configurazione: non c'è niente da proporre.",
  "errors.renovate.no_write":
    "Il connettore non ha il permesso di scrivere sul repository: copia il file e apri la pull request a mano.",
  "errors.renovate.github": "GitHub non ha accettato la richiesta.",

  // Errori del connettore Gitea nelle operazioni e nella proposta di Renovate
  // (internal/modules/devsecops/connectors/gitea/renovate.go).
  "errors.renovate.gitea": "Gitea non ha accettato la richiesta.",

  "errors.gitea.error": "Gitea ha risposto con un errore.",
  "errors.gitea.unavailable": "Gitea non è raggiungibile.",

  // Errori della GitHub App con un clic (internal/modules/devsecops/connectors/github/manifest.go).
  "errors.github_app.state": "La richiesta di creazione della App è scaduta o non è tua: ricomincia da Regia.",
  "errors.github_app.installation":
    "L'installazione non appartiene a nessuna App creata da Regia in questa organizzazione.",
  "errors.github_app.conversion": "GitHub non ha consegnato la App: riprova la creazione.",

  // Errori delle operazioni fuori produzione (internal/modules/devsecops/ops/ops.go, opsview.go).
  "errors.validation.devsecops.ops_engine": "Questo motore non è disponibile.",
  "errors.validation.devsecops.ops_workflow":
    "Indica il file del workflow o della pipeline (su GitHub sta in .github/workflows/, su Gitea in .gitea/workflows/ o .github/workflows/, e finisce con .yml).",
  "errors.validation.devsecops.ops_ref": "Indica il ramo su cui gira l'azione (per esempio main).",
  "errors.validation.devsecops.ops_integration": "Scegli l'integrazione del motore.",
  "errors.validation.devsecops.ops_sha": "Scrivi lo SHA del file per intero (40 o 64 caratteri esadecimali).",
  "errors.validation.devsecops.ops_finding_closed": "La vulnerabilità non è più da correggere.",
  "errors.validation.devsecops.service_archived":
    "Il servizio è archiviato: ripristinalo in Configurazione per avviare azioni.",
  "errors.validation.devsecops.ops_no_action": "Per questo servizio non c'è un'azione consentita di questo tipo.",
  "errors.validation.devsecops.ops_read_only": "Regia qui può solo leggere: manca la credenziale per avviare.",
  "errors.validation.devsecops.ops_not_approved": "La sicurezza non ha ancora approvato il file di questa azione.",
  "errors.validation.devsecops.ops_production":
    "La produzione passa solo dal cancello di rilascio: Regia non avvia azioni in produzione.",
  "errors.validation.devsecops.ops_rate_service":
    "Al massimo {max} richieste all'ora per questo servizio: riprova più tardi.",
  "errors.validation.devsecops.ops_rate_tenant":
    "Al massimo {max} richieste all'ora per l'organizzazione: riprova più tardi.",
  "errors.validation.devsecops.ops_sha_changed":
    "Il file del workflow è cambiato: la sicurezza deve riapprovarlo prima di avviare.",
  "errors.validation.devsecops.ops_update_closed": "L'aggiornamento è già chiuso.",
  "errors.validation.devsecops.ops_update_not_pending":
    "L'aggiornamento non è in attesa di approvazione: la proposta c'è già o Renovate non l'ha trovato.",
  "errors.validation.devsecops.ops_checks_not_passed":
    "Si unisce solo una proposta pronta, con i controlli riusciti sull'ultimo commit.",
  "errors.validation.devsecops.ops_no_pull": "Su questo ramo non c'è una pull request aperta.",
  "errors.validation.devsecops.ops_not_temporary":
    "Da qui si spengono solo gli ambienti temporanei di questa applicazione.",
  "errors.validation.devsecops.source_reason": "Inserisci una motivazione da 10 a 500 caratteri per il registro.",
  "errors.validation.devsecops.source_branch":
    "Indica un ramo valido o lascia il campo vuoto per usare quello predefinito.",
  "errors.validation.devsecops.source_repository":
    "Seleziona un repository disponibile oppure indica un URL pubblico GitHub valido.",
  "errors.validation.devsecops.ops_update_branch":
    "Il ramo dell'aggiornamento non è valido: Regia non lo passa al workflow.",
  "errors.validation.devsecops.ops_closed": "L'operazione è già chiusa.",

  "errors.servicenow.service_not_found": "Servizio CMDB inesistente.",
  "errors.servicenow.record_not_found": "Incidente o change di ServiceNow inesistente.",
  "errors.servicenow.error": "ServiceNow ha risposto con un errore.",
  "errors.servicenow.incident_linked": "Questo incidente di ServiceNow è già collegato a un incidente di Regia.",

  // Errori del connettore SonarQube (sola lettura).
  "errors.sonar.project_not_found": "Progetto Sonar inesistente.",
  "errors.sonar.error": "Sonar ha risposto con un errore.",
} satisfies Source;

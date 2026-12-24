# DevSecOps

L'area raccoglie ciò che le pipeline e gli strumenti di sviluppo producono (servizi, esiti dei controlli, rilasci, installazioni, SBOM, vulnerabilità, commit) e lo trasforma in fatti per applicazioni e richieste: gate di rilascio, vulnerabilità governate con scadenze ed eccezioni, rilasci pianificati e certificazione del change, metriche DORA, politica della pipeline, adozione dei template e operazioni sui repository. Non contiene il change e la sua autorizzazione (`internal/modules/change`), il catalogo delle applicazioni (`internal/modules/architecture`), i test di sicurezza e di collaudo (`internal/modules/sectest`, `internal/modules/testmgmt`) né i rischi (`internal/modules/risk`). Guida: [docs/devsecops.md](../../../docs/devsecops.md); note di sviluppo: [docs/development/devsecops.md](../../../docs/development/devsecops.md); API di push: [docs/devsecops-api.md](../../../docs/devsecops-api.md).

## Struttura

Il pacchetto radice è la facciata: `Register` (`devsecops.go`) crea il servizio e registra i fatti, `service.go` lo compone e `exports.go` riesporta tipi, costanti e funzioni dei sottopacchetti, così il resto di Regia importa solo `internal/modules/devsecops`. Il codice sta in dodici sottopacchetti, in quest'ordine: ognuno può importare solo quelli che lo precedono.

| Sottopacchetto | Cosa contiene |
|---|---|
| `core` | servizio di base (motore, orologio, collegamenti), impostazioni, permessi, registro |
| `vulns` | report e SBOM ricevuti, rilievi e loro ciclo di vita, eccezioni, piani di rimedio, VEX, politica delle scadenze |
| `plan` | piani di rilascio, autorizzazione del cambio, finestre e blocchi |
| `deploy` | servizi, ambienti, rilasci e deploy ricevuti; configurazione, inventario, prodotti |
| `ops` | operazioni sulle pipeline attraverso i motori CI/CD |
| `pipeline` | politica della pipeline e aderenza; controlli, commit, scansioni del codice, workflow |
| `devboard` | lavagne per servizio, rami in sviluppo, matrice degli ambienti |
| `flow` | pipeline e rami riuniti per applicazione, divisi per chi deve muoversi |
| `metrics` | metriche DORA, cruscotto del servizio, percorso dei rilasci, esito delle correzioni |
| `gate` | cancelli di rilascio: politica, regole, evidenze, deroghe |
| `release` | catalogo dei rilasci, lavagna, certificazione, fascicolo per il CAB, calendario dei cambi |
| `connect` | stato dei collegamenti delle applicazioni, l'unico giudizio su chi manda i dati, e chiavi delle pipeline |
| `remedy` | bonifica: campagne, interventi, aggiornamenti delle dipendenze, terze parti |
| `posture` | sintesi della sicurezza per chi decide, che cosa si raggiunge da Internet, risposta alle deroghe, domande a chi risponde delle applicazioni e azioni seguite fino al controllo che le chiude |
| `hosting` | piattaforme, protezioni e problemi che fermano, proposte per le installazioni da completare, differenze con le pipeline da confermare |
| `declared` | confronto fra ciò che dice una pipeline di dove gira un'applicazione e ciò che Regia sa: che cosa vale subito e che cosa conferma una persona |

Ogni sottopacchetto ha il suo `Service`, che incorpora quelli su cui si appoggia. Ciò che un sottopacchetto chiama in uno che lo segue passa dall'interfaccia `Upstream` del suo `service.go`, che il servizio della radice soddisfa: ogni voce è una dipendenza all'indietro, da togliere quando si può. Un simbolo nuovo usato da fuori va aggiunto a `exports.go`.

## Entità e tabelle

Lo schema è in `migrations/0000_baseline.sql`. Le query stanno in file `.sql` da cui si genera il codice, un pacchetto per area sotto `internal/`: `coresql` (servizi e dati comuni), `deploysql`, `gatesql`, `plansql`, `releasesql`, `vulnsql`, `remedysql`, `pipelinesql`, `metricssql`, `opssql`, `devboardsql`, `posturesql`, `hostingsql`. Ogni connettore ha il suo (`connectors/<nome>/internal/<nome>sql`). Restano scritte nel codice solo le query che si compongono secondo i filtri.

- Servizi, ambienti, installazioni → `services`, `environments`, `installations`, `deployments`, `deployments_live`, `deployments_waiting`, `branches` e la vista `application_release_services`.
- Dove girano e che cosa le difende → `platforms`, `protections`, `protection_targets`, `protection_blocks`; le funzioni `protection_works` e `shielded_installations` dicono quali protezioni valgono oggi e valgono per scadenze, mappa e rischi accettati.
- Rilasci → `releases`, `release_plans`, `release_manual_items`, `asset_releases`, `release_certifications`, `release_attestations`, `release_candidates`, `release_duties`; la vista `release_changes`, il change in `changes`, i blocchi in `change_blackouts`.
- Controlli, SBOM, prove → `check_runs`, `pipeline_checks`, `code_scans`, `sboms`, `sbom_components`, `sbom_edges`, `components`, `artifact_proofs`, `artifact_api_exceptions`.
- Vulnerabilità → `findings`, `vuln_reports`, `vuln_report_findings`, `vuln_events`, `vuln_policy`, `vuln_exceptions`, `vuln_exception_findings`, `vuln_remediation_steps`, `vuln_campaigns`, `vuln_recipes`, `vuln_statements`, `security_asks` (domande della sicurezza e risposte), `fix_attempts` (con `fix_attempt_*`, `fix_policy`, `fix_overrides`), `dependency_updates`, `renovate_policy`, `renovate_proposals`, `renovate_repo_configs`.
- Gate → `gate_policies`, `gate_policy_versions`, `gate_decisions`, `gate_overrides`, `gate_evidence_map`.
- Pipeline e adozione → `pipeline_profiles`, `pipeline_profile_versions`, `pipeline_policy`, `pipeline_policy_versions`, `pipeline_adoptions`.
- Metriche e operazioni → `metric_points`, `dora_settings`, `ops_actions`, `ops_requests`, `ops_settings`, `ops_file_states`.
- Connettori → `integrations`, `connector_repositories`, `connector_sync_state`, `connector_sync_runs`, `inbound_deliveries`, `servicenow_incidents`, `servicenow_changes`, `test_sets`, `test_set_items`, `test_runs`, `test_defects`, `code_quality`.
- Letti da altre aree: `elements`, `ext_application`, `spaces`, `org_units`, `members`, `relations`, `approval_requests`, `approval_policies`, `governance_bodies`, `meetings`.

## Flussi principali

- **Push dalla pipeline:** `internal/api/devsecops/devsecops.go` (`POST /api/v1/devsecops/…`), `internal/modules/devsecops/pipeline/push.go`, `deploy/ingest.go`, `deploy/ingest_release.go`, `deploy/ingest_deployment.go` (`IngestService`, `IngestRelease`, `IngestDeployment`), `internal/modules/devsecops/contract/contract.go`.
- **Gate di rilascio:** `internal/api/devsecops/devsecops_gate.go`, `internal/modules/devsecops/gate/gate_eval.go` (`Evaluate`), `gate_policy.go`, `gate_override.go`, `gate_release.go`.
- **Vulnerabilità governate:** `internal/api/devsecops/devsecops_vuln.go`, `internal/modules/devsecops/vulns/vulns.go`, `vulnlife.go`, `vulnpolicy.go`, `vulnexc.go`, `pipeline/vulnjob.go` (`RunVulnerabilities`).
- **Rilasci pianificati e certificazione:** `internal/api/devsecops/releases.go`, `internal/modules/devsecops/plan/plans.go`, `release/plan_items.go` (`PlanRelease`), `release/plans_manual.go` (`DeclarePlan`), `release/certification.go`.
- **Connettore e discovery:** `internal/api/devsecops/devsecops_github.go`, `internal/modules/devsecops/connectors/github/sync.go`, poi `ingest.go` del connettore e `internal/modules/devsecops/deploy/ingest.go`.

## Punti d'ingresso

Rotte in `internal/api/devsecops/` (quasi tutte sotto `/api/v1/devsecops`), per file:

- `devsecops.go`: push `POST …/services|check-runs|releases|deployments|sboms|vuln-reports|commits|branches|findings|lifecycles|pipeline-checks|service-inventories`; letture `overview`, `elements/{ref}/{panel,third-party,pipelines,context,sources}`, `services/{id}`, `config`, `installations`, `scope`; `PUT …/config/settings`.
- `releases.go`: `releases`, `release-plans`, `asset-releases`, `release-items`, `release-settings`, `changes/{number}/certification`.
- `devsecops_gate.go`: `gate`, `gate/preview`, `gate/release`, `gate/policies/{env}`, `gate/overrides`, `gate/decisions`.
- `devsecops_vuln.go`, `devsecops_fix.go`, `devsecops_campaign.go`, `devsecops_proofs.go`, `devsecops_remedies.go`: `vuln/{dashboard,items,bulk,manual,exceptions,cves,statements,config…,fixes,campaigns,recipes,remedies}`, `dependency-updates`, `renovate/…`, `artifact-evidence`.
- `devsecops_board.go`, `devsecops_dora.go`, `devsecops_env.go`, `devsecops_policy.go`: cruscotti (`dashboard`, `release-board`, `journeys`, `signals`), `pipelines/applications`, `dora`, `envs`, `env-matrix`, `promotion`, `policy`, `adherence`, `adoption/…`.
- `devsecops_posture.go`: `posture`, `posture/library`, `posture/asks`, `posture/installs/{id}/seen`, `actions`, `actions/{id}/steps`, `actions/decisions`, `fleet`, `vuln/exceptions/{id}/decision`.
- `devsecops_reach.go`: `reach`, `reach/missing`, `platforms[/{id}]`, `protections[/{id}[/blocks|/verify]]`; il consiglio è `POST /api/v1/ai/reach-advice`.
- `devsecops_ops.go`: `ops/catalog`, `ops/requests`, `ops/settings` e le rotte del portale fornitori `/api/v1/supplier-portal/ops/…`.
- `change_calendar.go`: `GET /api/v1/changes/calendar`, `/api/v1/change-blackouts`.
- File per connettore (`devsecops_github.go`, `devsecops_github_app.go`, `devsecops_gitlab.go`, `devsecops_gitea.go`, `devsecops_servicenow.go`, `devsecops_sonar.go`, `devsecops_alm.go`): `…/{connettore}/integrations[/{id}…]`, `webhook/{integration}`.

Lavori periodici (`cmd/regia/serve.go`): `RunDora` (`REGIA_DORA_INTERVAL`, lavoro `dora`), `RunVulnerabilities` (`REGIA_VULNERABILITY_INTERVAL`, lavoro `vulnerabilities`) e la sincronizzazione di ogni connettore (tabella sotto). Agganci al nucleo: `eng.On(architecture.EventAppSLAChange, …)` in `Register` (`devsecops.go`) e `ap.OnClose` per le eccezioni di vulnerabilità (`vulns/vulnexc.go`) e gli override del gate (`gate/gate_override.go`); il modulo emette gli eventi `devsecops.change`, `devsecops.change.in_production` e `devsecops.change.planned`, ascoltati da `internal/modules/change`.

## Connettori

Sotto `internal/modules/devsecops/connectors/`; ognuno ha `service.go` (`New`), `sync.go` (`RunDue`, avviato da `cmd/regia/serve.go`) e un cablaggio in `cmd/regia/devsecops_<nome>.go`. Tutti leggono soltanto e consegnano oggetti del contratto neutro (`contract/`).

| Nome | A che cosa si collega | File d'ingresso |
|---|---|---|
| `github` | GitHub e GitHub Enterprise Server: repository, workflow, rilasci, commit, adozione dei template, discovery | `connectors/github/service.go`, `sync.go` |
| `gitlab` | GitLab (gitlab.com e self-managed): progetti, pipeline, rilasci | `connectors/gitlab/service.go`, `sync.go` |
| `gitea` | Gitea e Forgejo, anche self-hosted | `connectors/gitea/service.go`, `sync.go` |
| `servicenow` | ServiceNow: incidenti e change dei servizi CMDB associati | `connectors/servicenow/service.go`, `sync.go` |
| `alm` | OpenText ALM / Quality Center: test set, esecuzioni, difetti | `connectors/alm/service.go`, `sync.go` |
| `sonar` | SonarQube Server e Cloud: quality gate e metriche | `connectors/sonar/service.go`, `sync.go` |

Librerie condivise: `commitsync` (cursori dei commit per GitHub e Gitea), `profile` (profili di pipeline e adozione guidata), `outbound` (proxy in uscita), e i client `ghapi`, `glapi`, `giteaapi`, `snapi`, `sonarapi`, `almapi`. Guide: [docs/devsecops-github.md](../../../docs/devsecops-github.md), [gitlab](../../../docs/devsecops-gitlab.md), [gitea](../../../docs/devsecops-gitea.md), [servicenow](../../../docs/devsecops-servicenow.md), [alm](../../../docs/devsecops-alm.md), [sonar](../../../docs/devsecops-sonar.md).

## Permessi

- `devsecops.write` (`rbac.DevsecopsWrite`) e `devsecops.gate` (`rbac.DevsecopsGate`): push dei dati e domanda del gate, ruolo «Pipeline» per i token API.
- `release.read` (`rbac.ReleaseRead`): interrogare il gate di rilascio, ruolo «Pipeline di rilascio». `release.manage` (`rbac.ReleaseManage`): pianificare i rilasci, ruolo «Release manager».
- `devsecops.admin` (`rbac.DevsecopsAdmin`): gate, SLA, politica della pipeline, soglie DORA; `devsecops.vuln` (`rbac.DevsecopsVuln`): lavorare sulle vulnerabilità. Di serie: «Responsabile DevSecOps» (`devsecops_admin`) li ha entrambi; «Sicurezza operativa» (`security_ops`) ha `devsecops.vuln`.
- `vuln.read`, `provider.read`, `incident.read`, `element.read`/`element.write`, `architecture.write` per le letture e le modifiche al catalogo.
- Le integrazioni dei connettori si leggono con `tenant.admin` e si modificano con `tenant.admin` e una sessione (non con un token API): `shared.AdminOnly`, `shared.AdminSession`.
- `tenant.admin` ha `*` e passa ogni controllo: quando supera una regola che a un'altra persona direbbe di no, agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Lavori misurati con `telemetry`: `dora`, `vulnerabilities`, `github_sync`, `github_adoptions`, `gitlab_sync`, `gitea_sync`, `servicenow_sync`, `alm_sync`, `sonar_sync` compaiono nelle serie `regia_job_*` con etichetta `worker`. Le chiamate a GitHub, GitLab e ServiceNow producono span figli (`telemetry.Instrument`). Il modulo calcola inoltre le metriche DORA in `metric_points`, che sono dati di prodotto e non metriche Prometheus. Il resto è in `docs/observability.md`.

## Configurazione

- Intervalli dei lavori: `REGIA_GITHUB_INTERVAL`, `REGIA_GITLAB_INTERVAL`, `REGIA_GITEA_INTERVAL`, `REGIA_SERVICENOW_INTERVAL`, `REGIA_ALM_INTERVAL`, `REGIA_SONAR_INTERVAL` (predefinito 1 minuto), `REGIA_DORA_INTERVAL` (1 ora), `REGIA_VULNERABILITY_INTERVAL` (15 minuti); zero disattiva il lavoro, `REGIA_WORKERS=off` ferma tutto.
- Rete: `REGIA_CONNECTOR_ALLOW_PRIVATE` (abilita la rete interna sulle singole integrazioni), `REGIA_CONNECTOR_PROXY` (proxy in uscita), `REGIA_WEBHOOK_ALLOW_PRIVATE`.
- Impostazioni dell'organizzazione: ambienti di produzione, giorni di obsolescenza, politica delle vulnerabilità, politica del gate per ambiente, soglie DORA, politica della pipeline.

## Prove

- Unitarie: `go test ./internal/modules/devsecops/...`
- D'integrazione: `go test -tags devtools -run '^(TestDevsecops|TestGateRelease|TestDevsecopsVulnerabilities|TestReleasesElements|TestDevsecopsDora|TestPipelinePolicy|TestGitHubConnectorSync|TestGitLabConnectorSync|TestGiteaConnector|TestServiceNowConnector|TestSonarConnector|TestAlmConnector)$' ./internal/itest`
- Dal browser: `web/e2e/devsecops/` e `web/e2e/delivery/` (per esempio `devsecops-panels.spec.ts`, `release.spec.ts`).

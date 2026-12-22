# Gestione dei test

Il modulo `testmgmt` è la gestione dei test nativa di Regia: il piano (casi con passi, cartelle, versioni, copertura), i cicli su versione e ambiente, l'esecuzione passo per passo, i bug aperti dai passi, i test automatici da JUnit, la migrazione da ALM, il collaudo con piani e riserve (accettazione firmata), la regressione per rischio e la tracciabilità del progetto. I casi sono elementi del motore (tipo `test_case`); cicli, esecuzioni e difetti stanno nelle tabelle generiche dei test, con origine `native`, `import` o `alm`. Non contiene il connettore ALM in lettura (`devsecops`), i test di sicurezza (`sectest`) né i requisiti (`requirements`). Guide: [docs/test-management.md](../../../docs/test-management.md) e [docs/development/test-management.md](../../../docs/development/test-management.md).

## Entità e tabelle

- Caso di test (`elements` con `ext_test_case`), versioni (`test_case_versions`) e cartelle (`test_folders`): letti e scritti. Legame «verifica» tramite `relations`.
- Cicli (`test_sets`), test pianificati (`test_set_items`), esecuzioni (`test_runs`, `test_run_steps`) e difetti (`test_defects`): letti e scritti.
- Collaudo: bersagli (`acceptance_targets`), piani (`acceptance_plans`), riserve (`acceptance_conditions`), requisiti e lacune (`acceptance_requirements`, `acceptance_gaps`), verbali (`acceptance_records`), firme tramite `approval_requests`. Anomalie condivise con i programmi (`shared_defects`, `defect_checks`) e incarichi (`program_duties`).
- Regressione (`test_regression_proposals`) e importazioni ALM (`alm_imports`): letti e scritti.
- Impostazioni (`testing_settings`, `testing_app_source`): lette e scritte.
- Letti: spazi, tipi, stati (`spaces`, `element_types`, `options`), ruoli e persone, integrazioni (`integrations`), commit degli elementi (`element_commits`, `element_commit_files`) e work package.

Le query sono in `internal/testsql`, un file per area (`cases.sql`, `cycles.sql`, `runs.sql`, `acceptance*.sql`, `conditions.sql`, `regression.sql`, `alm_imports.sql`, `junit.sql`, `traceability.sql`, `settings.sql`, …). Il modello di partenza è in `starter/`.

## Flussi principali

- **Caso di test e copertura:** `internal/api/testmgmt/routes.go` → `internal/api/testmgmt/testing.go` → `cases.go`, `cases_update.go`, `traceability.go` → `internal/testsql/cases.sql`.
- **Ciclo, esecuzione, bug dal passo:** `internal/api/testmgmt/testing.go` → `cycles.go`, `runs.go` → `internal/testsql/cycles.sql`, `runs.sql`, `run_bugs.sql`.
- **Collaudo firmato e riserve:** `internal/api/testmgmt/testing_acceptance.go`, `acceptance_plans.go` → `acceptance.go`, `acceptance_plan.go`, `conditions.go` → `internal/testsql/acceptance*.sql`, `conditions.sql`.
- **Importazione ALM e JUnit:** `internal/api/testmgmt/testing.go` → `almimport.go`, `junit.go` → `internal/testsql/alm_imports.sql`, `junit.sql`.
- **Regressione per rischio e proposte AI:** `internal/api/testmgmt/testing_regression.go`, `testing_ai.go` → `regression.go`.

## Punti d'ingresso

Rotte in `internal/api/testmgmt/` (registrate da `routes.go`), sotto `/api/v1/testing`:

- Piano (`testing.go`): `POST /setup`, `GET /spaces`, `GET /plan`; cartelle `/folders`; casi `/cases`, `/cases/{ref}` con `versions`, `verifies`, `runs`; `GET /coverage/{ref}`.
- Cicli ed esecuzioni: `/cycles`, `/cycles/{id}` con `items`; `/items/{id}` e `/items/{id}/runs`; `GET /mine`; `/runs/{id}` con `steps/{n}` e `steps/{n}/bug`, `finish`.
- Impostazioni e importazioni: `/settings`, `/settings/applications/{ref}`, `POST /junit`, `/alm-imports` (anteprima, avvio, `{id}/{action}`).
- Collaudo: `POST /cycles/{id}/acceptance`, `GET /api/v1/approvals/steps/{id}/signature`, `/api/v1/projects/{ref}/traceability` (e `.csv`).
- Regressione e AI: `/cycles/{id}/regression`, `/ai/proposals` (con `decide`).
- Preparazione di programma: `GET|POST /program-preparation` e `POST /program-preparation/{id}/submit`; piano di collaudo `GET|PUT /cycles/{id}/acceptance-plan` e `POST .../acceptance-plan/conditions`. Queste ultime richiedono la sola sessione di un membro.

Lavoro periodico: `RunConditionReminders` (`reminders.go`), ogni `REGIA_TESTING_CONDITION_INTERVAL` (1 ora): solleciti delle riserve di collaudo («in scadenza», «oggi», «scaduta»). Il modulo registra anche una fonte di scadenze del nucleo (`acceptance_condition`).

## Permessi

- `testing.write`: casi, cartelle, cicli e pianificazione; ruolo `test_manager`.
- `testing.execute`: eseguire i test e aprire i bug dai passi; ruoli `tester` e `test_manager`.
- `testing.admin`: impostazioni del modulo e importazioni ALM (anche `tenant.admin`).
- Definiti in `internal/platform/rbac/testing.go`; la lettura segue `element.read`.
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)). Azioni registrate: `testing.case.*`, `testing.cycle.*`, `testing.condition.*`, `testing.alm_import.*`, `testing.acceptance.*`.

## Metriche

`RunConditionReminders` usa `telemetry.Job`: `regia_job_runs_total`, `regia_job_errors_total`, `regia_job_items_total` (avvisi inviati) e `regia_job_duration_seconds` con l'etichetta del lavoro `condition_reminders`. Per il resto valgono le metriche HTTP e del database di [docs/observability.md](../../../docs/observability.md).

## Configurazione

- `REGIA_TESTING_CONDITION_INTERVAL`: frequenza dei solleciti (di serie `1h`; zero li disattiva), in `internal/platform/config/workers.go`; con `REGIA_WORKERS=off` nessun lavoro parte.
- Impostazioni dell'organizzazione (`testing_settings`, e per applicazione `testing_app_source`): origine dei dati dei test (nativa, ALM o entrambe), criteri di uscita del ciclo.

## Prove

- Unitarie: `go test ./internal/modules/testmgmt/... ./internal/api/testmgmt/...`
- Integrazione: `go test -tags devtools -run '^(TestTestManagementPlan|TestTestManagementCycles|TestTestManagementJUnitAndTool|TestTestManagementALMMigration|TestTestManagementVariants|TestTestManagementRegression|TestTestManagementRemoveCase|TestTestCaseReadyIsNotClosed|TestSignedAcceptance)$' ./internal/itest`
- Browser: `web/e2e/delivery/test-management.spec.ts`, `web/e2e/delivery/test-management-alm.spec.ts`, `web/e2e/delivery/test-regression.spec.ts`, `web/e2e/delivery/quality-cycles.spec.ts`.

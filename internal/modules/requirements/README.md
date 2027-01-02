# Requisiti, deroghe e copertura

Il modulo `requirements` tiene i requisiti di una richiesta, di un progetto e di ogni applicazione toccata: da dove nascono (valutazioni, questionari, cataloghi, a mano), la matrice requisito × impatto con lo stato di ogni cella, la verifica con firma, le deroghe (eccezioni) con scadenza e approvazione e la copertura che alimenta il controllo del gate di rilascio. Non contiene le valutazioni che producono i requisiti (`reviews`), i test di sicurezza che li verificano (`sectest`) né il gate di rilascio vero e proprio (`devsecops`): questo modulo ne fornisce il controllo `requisiti_rilascio`. Guida: [docs/development/requirements-module.md](../../../docs/development/requirements-module.md) e [docs/waivers.md](../../../docs/waivers.md).

## Entità e tabelle

- Requisito (`elements` con `ext_requirement`) e applicabilità (`applicability`): letto e scritto. Matrice delle celle e verifiche (`requirement_verifications`, `scope_impacts`, `ext_impact`).
- Cataloghi (`requirement_catalogs`): bozza e versione pubblicata; impostazioni (`requirement_settings`) e classi di deroga (`waiver_classes`).
- Deroga (`elements` con `ext_exception`) con allegati (`attachments`) e approvazione (`approval_requests`, `approval_policies`).
- Proposte dalle valutazioni (`review_requirement_proposals`, `review_catalog_proposals`, `review_prescriptions`): lette per generare i requisiti.
- Bersagli (`ext_application`, `ext_work_package`, `project_requests`, `releases`, `ext_security_test`, `check_runs`, `findings`): letti per la copertura e la verifica automatica.
- Ruoli e persone (`roles`, `role_assignments`, `members`, `org_units`, `unit_members`, `groups`): letti per sapere chi realizza e chi verifica.

Le query sono in `internal/reqsql`. I cataloghi e i modelli d'esempio sono in `starter/` (per esempio `requirement_standard.json`, `exception_standard.json`).

## Flussi principali

- **Requisito e verifica di una cella:** `internal/api/requirements/routes.go` → `internal/api/requirements/requirements.go` → `requirement.go` (`ready`, `verify`) → `internal/reqsql`.
- **Deroga:** `internal/api/requirements/requirements.go` → `exception.go` (creazione, rinnovo, approvazione tramite `approval.OnClose`) → `internal/reqsql`.
- **Catalogo e baseline:** `internal/api/requirements/requirements.go` (`requirement-config/...`) → `catalog.go`, `config_queries.go` → `provision.go`.
- **Copertura e gate di rilascio:** `internal/api/requirements/requirements.go` (`releaseGate`) → `coverage.go` → `requirements.go` (`releaseGuard`).
- **Operazioni in blocco:** `internal/api/sectest/sectest.go` (`requirementsBulk`, rotta `POST /api/v1/elements/{ref}/requirements/bulk`) → `bulk.go`, `bulk_verify.go`; quanto c'è da fare per chi guarda: `GET` sulla stessa rotta → `bulk_counts.go`.

## Punti d'ingresso

Rotte in `internal/api/requirements/routes.go`:

- Requisiti: `GET /api/v1/requirements/inbox`; `GET|POST /api/v1/elements/{ref}/requirements` (con `.csv` e `baseline`); `GET|PATCH /api/v1/requirements/{ref}`; `POST /api/v1/requirements/{ref}/cells/{impact}/ready|verify`.
- Deroghe: `POST /api/v1/requirements/{ref}/exceptions`; `GET|PATCH /api/v1/exceptions/{ref}`.
- Gate: `GET /api/v1/release-gate` (richiede `release.read`, pensata per le pipeline).
- Configurazione: `GET /api/v1/requirement-config`; `PUT .../settings`, `PUT .../exception-policy`; `GET .../export`, `POST .../import`, `POST .../preview`; `POST .../catalogs/validate`, `GET .../catalogs/{key}`, `PUT|DELETE .../catalogs/{key}/draft`, `POST .../catalogs/{key}/publish`.

Aggancio al nucleo (`requirements.go`, `Register`): fatti sui tipi richiesta, progetto, impatto, work package, requisito e deroga; controllo `requisiti_rilascio` (`eng.Guard`); azioni delle regole di processo; reazione alla conclusione delle valutazioni (`eng.OnTransition`); chiusura dell'approvazione della deroga (`ap.OnClose`). Lavoro periodico: `RunExpiry` (`exception.go`), avviato da `cmd/regia/serve.go` ogni `REGIA_REQUIREMENT_INTERVAL` (1 ora), che avvisa delle deroghe in scadenza e fa scadere quelle terminate.

## Permessi

- `element.read`: legge requisiti e catalogo; `element.write`: crea e modifica requisiti e deroghe (anche il titolare o il richiedente della deroga).
- `requirements.admin`: cataloghi, baseline, impostazioni e politica delle deroghe; lo ha il ruolo `requirements_admin` e, per implicazione, chi ha `process.admin` (`internal/platform/rbac/requirements.go`). Vale anche per chi è responsabile dell'area o di un catalogo (configurazione delegata).
- `release.read`: interroga il gate di rilascio.
- La verifica richiede un verificatore diverso da chi realizza (separazione dei compiti, `errSoD` in `requirement.go`).
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)). Azioni registrate: `requirement.*`, `requirement_catalog.*`, `exception.*`, `exception_policy.update`, `requirement_settings.update`.

## Metriche

`RunExpiry` usa `telemetry.Job`: `regia_job_runs_total`, `regia_job_errors_total`, `regia_job_items_total` (preavvisi e scadenze) e `regia_job_duration_seconds` con l'etichetta del lavoro `requirement_expiry`. Per il resto valgono le metriche HTTP e del database di [docs/observability.md](../../../docs/observability.md).

## Configurazione

- `REGIA_REQUIREMENT_INTERVAL`: frequenza del lavoro di scadenza (di serie `1h`; zero lo disattiva), in `internal/platform/config/workers.go`; con `REGIA_WORKERS=off` nessun lavoro parte.
- Impostazioni dell'organizzazione (`requirement_settings`, classi in `waiver_classes`): livelli di rischio, durata e approvatori delle deroghe, cataloghi pubblicati, dalle rotte `requirement-config`.

## Prove

- Unitarie: `go test ./internal/modules/requirements/... ./internal/api/requirements/...`
- Integrazione: `go test -tags devtools -run '^(TestRequirements|TestRequirementsOnProject|TestRequirementsFromQuestionnaires|TestWaiversUniformExceptions)$' ./internal/itest`
- Browser: `web/e2e/demand/requirements.spec.ts`, `web/e2e/demand/requirements-questionnaires.spec.ts`, `web/e2e/governance/waivers.spec.ts`.

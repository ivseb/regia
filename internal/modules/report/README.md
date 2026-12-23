# Report, indicatori e portale

Il modulo `report` è l'avanzamento del demand e dei progetti: status report periodici con semafori precompilati dai dati, cruscotto di portafoglio con numeri che portano alla query corrispondente, pagina iniziale con una vista per attività, grafici che ognuno si fa, indicatori configurabili con monitoraggio per eccezione e portale del richiedente (richieste, chiarimenti, chiusure, catalogo, documenti da scrivere). Legge solo aggregati del budget e dei costi: tariffe e singole voci restano a `finance`. Non contiene la graduatoria (`portfolio`), il piano dei progetti (`projects`) né le richieste vere e proprie (`demand`).

## Come è diviso

La radice è la facciata: `report.go` costruisce il servizio e registra i campi di ricerca del cruscotto, `service.go` riunisce i servizi dei sottopacchetti, `exports.go` riesporta ciò che il resto di Regia usa. Chi sta fuori importa solo `regia/internal/modules/report`.

| Sottopacchetto | Che cosa contiene |
|---|---|
| `core` | servizio di base, orologio, impostazioni, tipi dello status report e della fotografia, catalogo delle misure |
| `status` | status report: fotografia, bozza, modifica, confronto, esportazione, promemoria, richiesta di aggiornamento |
| `indicators` | indicatori: definizione, periodo, calcolo, valori a mano, pacchetto di partenza |
| `dashboard` | cruscotto di portafoglio e disposizione dei riquadri; pagina iniziale della persona (`home.go`): quali viste ha e come le ha sistemate |
| `charts` | dati dei grafici: combinazioni ammesse (`spec.go`), gruppi e voci delle richieste aperte. Le vulnerabilità le conta `devsecops` (`GroupVulns`), che l'API passa al servizio |
| `portal` | portale del richiedente: catalogo, bozze, vista della richiesta, chiarimenti, allegati, chiusura |

`core` non importa gli altri; `status`, `indicators`, `dashboard`, `charts` e `portal` importano `core`, e `dashboard` e `portal` i tipi di `status`.

## Entità e tabelle

- Status report (`status_reports`) e periodicità (`status_report_schedules`, con promemoria): letti e scritti. Impostazioni (`report_settings`).
- Cruscotto di portafoglio (`dashboards` per il layout; lettura di `elements`, `ext_demand`, `ext_project`, `cost_rollups`, `ev_snapshots`, `budgets`, `budget_lines`): letti, salvo il layout.
- Pagina iniziale: una riga di `dashboards` per persona, con il nome `home`. Si salvano solo le differenze dalle viste date dai ruoli: un ruolo nuovo porta la sua vista, uno tolto se la riprende.
- Grafici salvati: viste salvate (`views`, modulo `views`) con `page` «charts» e `kind` «report»; la condivisione è la stessa delle viste degli elenchi.
- Indicatori (`indicators`) e valori per periodo (`indicator_values`): letti e scritti; le misure leggono `requirement_verifications`, `releases`, `deployments`, `changes` e altri.
- Portale: voci del catalogo (`portal_entries`), bozze (`portal_drafts`, `portal_draft_files`), impostazioni (`portal_settings`). Letti e scritti.
- Chiarimenti (`clarifications`) e richieste di chiusura (`request_closures`): letti e scritti, con commenti e allegati (`comments`, `attachments`) e notifiche.
- Richiesta e progetto visti dal richiedente (`elements`, `project_requests`, `delivery_impacts`, `ext_review`, `ext_work_package`, `ext_milestone`): letti. Bozze guidate (`guided_drafts`) lette e scritte.

Le query sono in `internal/reportsql` (`dashboard.sql`, `statusreport.sql`, `indicators.sql`, `measures.sql`, `reminders.sql`, `settings.sql`, `snapshot.sql`, `project.sql`, `misc.sql`) e in `internal/portalsql` (`drafts.sql`, `catalog_entries.sql`, `catalog_config.sql`, `clarifications.sql`, `closing.sql`, `requests.sql`, `request_view.sql`, `support.sql`, `settings.sql`, `units.sql`, `draft_files.sql`, `demand_fields.sql`, `reminder.sql`). Il pacchetto di indicatori di partenza è `indicators/starter/indicators.json`.

## Flussi principali

- **Status report:** `internal/api/report/routes.go` → `internal/api/report/report.go` (`CreateStatusReport`, `SubmitStatusReport`) → `status/statusreport.go` (e `status/snapshot.go` per il precompilato) → `internal/reportsql/statusreport.sql`.
- **Indicatore:** `internal/api/report/indicators.go` (`IndicatorsInit`, `computeIndicator`) → `indicators/indicator.go`, `indicators/indicator_compute.go` (`CheckIndicators`) → `indicators/measures.go` → `internal/reportsql/indicators.sql`.
- **Portale, invio di una richiesta:** `internal/api/report/report.go` (`savePortalDraft`, `submitPortalDraft`) → `portal/portal.go` → `internal/portalsql/drafts.sql`.
- **Chiarimenti e chiusura dal portale:** `internal/api/report/report.go` (`askClarification`, `askRequestClose`) → `portal/portal_clarifications.go`, `portal/portal_closing.go` → `internal/portalsql/clarifications.sql`, `closing.sql`.
- **Catalogo del portale:** `internal/api/report/portal_catalog.go` → `portal/portal_catalog.go` (modulo) → `internal/portalsql/catalog_entries.sql`.

## Punti d'ingresso

Rotte registrate da `internal/api/report/routes.go` e dai file indicati:

- Status report (`report.go`, e `routes.go` per i percorsi del progetto): `GET|POST /api/v1/demand/requests/{ref}/status-reports` (anche `prefill`, `schedule`, `ask-update`); `GET|PATCH|DELETE /api/v1/status-reports/{id}` con `refresh`, `submit`, `acknowledge`, `compare`, `export.md`. Gli stessi su `/api/v1/projects/{ref}/status-reports` e `/api/v1/project-reports/{id}`.
- Impostazioni e cruscotto: `GET|PUT /api/v1/report/settings`, `GET /api/v1/dashboard/portfolio`, `GET|PUT /api/v1/dashboard/portfolio/layout`.
- Pagina iniziale e grafici (`internal/api/home`): `GET|PUT /api/v1/home`, `GET /api/v1/charts/data`.
- Indicatori (`indicators.go`): `/api/v1/indicators` (elenco, creazione, `catalog`, `summary`, `starter`, `quality-settings`, `{id}` con `compute`) e `GET /api/v1/monitoring`.
- Portale richiedente (`report.go`, `portal_edit.go`, `report_attachments.go`): `GET /api/v1/portal`, `similar`, `settings`, bozze (`/portal/drafts`, `submit`, `files`), richieste (`/portal/requests/{ref}` con `close-ask`, `nudge`, `clarifications`, `return-answer`), `POST /api/v1/portal/closures/{id}/answer`, `POST /api/v1/portal/clarifications/{id}/answer`, `GET /api/v1/portal/people`.
- Catalogo e supporto (`portal_catalog.go`): `/api/v1/portal/catalog` (elenco, creazione, `order`, `{key}`, `publish`, `draft`, `preview`) e `POST /api/v1/portal/support/{ref}`.
- Documenti da scrivere dal portale (`portal_documents.go`): `/api/v1/portal/documents` e `{ref}` con `lock`, `review`, `complete`.

Lavori periodici, avviati da `cmd/regia/serve.go`:

- `RunReminders` (`status/reminders.go`): promemoria dei status report, ogni `REGIA_REPORT_INTERVAL` (1 ora).
- `RunIndicators` (`indicators/indicator_compute.go`): calcolo degli indicatori del periodo corrente e chiusura del precedente, ogni `REGIA_INDICATORS_INTERVAL` (1 ora).

## Permessi

- `element.read`: legge cruscotto, indicatori, impostazioni e status report (anche solo su alcune unità).
- Scrivere uno status report: ruoli `project_manager`, `demand_manager`, `pmo` sulla richiesta o sul progetto; prenderne visione: `sponsor`, `pmo` o `portfolio.admin`.
- Pagina iniziale e grafici: nessun permesso in più. Una vista non apre dati che la persona non legge e un grafico, anche condiviso, conta solo ciò che chi lo guarda può aprire.
- `portfolio.admin`: configura indicatori e impostazioni del report e del portale; lo ha di serie il ruolo `portfolio_manager`.
- Portale: `portal.submit` (ruolo `requester`) oppure `element.write`; i dati finanziari di dettaglio solo con `finance.read`.
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)). Azioni registrate: `status_report.*`, `report.indicator.*`, `report.settings.update`, `portal.entry.*`, `portal.settings.update`.

## Metriche

I due lavori usano `telemetry.Job`: `regia_job_runs_total`, `regia_job_errors_total`, `regia_job_items_total` e `regia_job_duration_seconds` con etichetta `report_reminders` (promemoria inviati) e `indicators` (indicatori calcolati). Per il resto valgono le metriche HTTP e del database di [docs/observability.md](../../../docs/observability.md).

## Configurazione

- `REGIA_REPORT_INTERVAL` e `REGIA_INDICATORS_INTERVAL`: frequenza dei due lavori (`internal/platform/config/workers.go`; zero li disattiva; `REGIA_WORKERS=off` ferma tutti i lavori).
- Impostazioni dell'organizzazione: periodicità e giorni di preavviso dei report (`report_settings`), catalogo e regole del portale (`portal_settings`, **Configurazione → Portale**), soglie di qualità degli indicatori. Guide: [docs/indicators.md](../../../docs/indicators.md), [docs/development/portal-catalog.md](../../../docs/development/portal-catalog.md).

## Prove

- Unitarie: `go test ./internal/modules/report/... ./internal/api/report/...`
- Integrazione: `go test -tags devtools -run '^(TestIndicatorsStarterPack|TestIndicatorsConfigAndPermissions|TestMonitoringByException|TestReportDashboardPortal|TestPortalProjectProgress|TestPortalClarifications|TestPortalCatalog|TestRequesterWithdrawal|TestPortalSponsorReturn|TestHomeViewsFromRoles|TestChartsCountOnlyWhatIsVisible|TestChartListsAVulnerabilityOncePerService)$' ./internal/itest`
- Browser: `web/e2e/interface/home-charts.spec.ts`, `web/e2e/governance/indicators.spec.ts`, `web/e2e/projects/status-report-tolerances.spec.ts` e i file `portal*.spec.ts` in `web/e2e/demand/`.

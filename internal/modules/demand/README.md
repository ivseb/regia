# Demand

L'area gestisce le richieste (demand): creazione, dati della domanda (stime, driver, date, unità, sponsor), controlli del processo, fatti per le approvazioni e il budget collegato, e la campagna di demand (raccolta, stime, workshop, chiusura con fotografia del portafoglio). Non contiene il motore dei processi e delle approvazioni (`internal/engine`), la conversione in progetti (`internal/modules/demandproject`, `internal/modules/projects`), le analisi tecniche e gli impatti (`internal/modules/architecture`) né il budget (`internal/modules/finance`). Note di sviluppo: [docs/development/demand.md](../../../docs/development/demand.md), [docs/development/request-path.md](../../../docs/development/request-path.md), [docs/development/involve-team.md](../../../docs/development/involve-team.md), [docs/development/budget-link.md](../../../docs/development/budget-link.md); guida alla campagna: [docs/demand-campaign.md](../../../docs/demand-campaign.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/demand/internal/{requestsql,campaignsql,planningsql}/*.sql`.

- Richiesta → elemento di tipo `business_request` in `elements`, con i dati della domanda in `ext_demand` (modello iniziale in `starter/demand_standard.json`); campi in `field_defs`, `type_fields`, `option_sets`, `options`.
- Impostazioni di organizzazione → `demand_settings` (per esempio il blocco dei contenuti in portafoglio, `frozen.go`).
- Campagna → `demand_campaigns`, con `demand_campaign_phases`, `demand_campaign_deadlines`, `demand_campaign_invites`, `demand_campaign_reminders`.
- Fotografia del portafoglio alla chiusura → `portfolio_baselines`, `portfolio_baseline_items`.
- Budget e esercizi collegati (lettura) → `budgets`, `budget_lines`, `budget_periods`, `fiscal_years`.
- Processo e approvazioni (lettura) → `process_definitions`, `process_versions`, `approval_requests`, `approval_policies`, `governance_bodies`, `governance_body_members`, `meeting_items`.
- Altri letti: `org_units`, `members`, `groups`, `group_members`, `roles`, `role_assignments`, `project_requests`, `delivery_impacts`, `notifications`.

## Flussi principali

- **Creare e modificare una richiesta:** `internal/api/demand/requests.go` (`createRequest`, `updateRequest`), `internal/modules/demand/demand.go` (`Create`, `UpdateData`), `data_edit.go`, `internal/modules/demand/internal/requestsql/`.
- **Percorso e passaggi di una richiesta:** `internal/api/demand/request_path.go` (`percorso`, `correctPhase`, `applyProcessProposal`), `internal/modules/demand/path_queries.go`, `what_is_asked.go`.
- **Campagna di demand:** `internal/api/demand/demand_campaign.go`, `internal/modules/demand/campaign.go` (`Create`, `Update`, `Open`), `campaign_people.go` (inviti), `campaign_requests.go` (richieste e workshop), `campaign_baseline.go` (`Close`, `TakeBaseline`), `campaign_approval.go` e `campaign_approved.go` (una sola approvazione per tutte).
- **Solleciti e censimento della campagna:** `internal/modules/demand/campaign_reminders.go` (`RunReminders`), `campaign_census.go` (`Census`), `campaign_deadlines.go`.

## Punti d'ingresso

Rotte in `internal/api/demand/`:

- `requests.go`: `POST /api/v1/demand/requests`, `PATCH /api/v1/demand/requests/{id}`, `POST /api/v1/elements/{ref}/budget-check`.
- `request_path.go`: `GET /api/v1/elements/{ref}/path`, `POST /api/v1/elements/{ref}/resume/enable`, `GET|POST /api/v1/elements/{ref}/correct-phase`, `GET /api/v1/elements/{ref}/process-proposals`, `POST …/process-proposals/{key}`.
- `summary_budget.go` e `default_tab.go`: `GET /api/v1/elements/{ref}/summary`, `GET /api/v1/architecture/applications/{ref}/360`.
- `expected_estimates.go`: `GET /api/v1/elements/{ref}/estimates-awaited`, `POST …/estimates-awaited/{impact}/nudge`.
- `involve_team.go`: `POST /api/v1/involve/preview`, `POST /api/v1/involve`.
- `demand_campaign.go` (prefisso `/api/v1/demand/campaigns`): elenco e creazione, `current`, `years`, `fields`, `{id}` (lettura e modifica), `{id}/groups`, `{id}/deadlines`, `{id}/open`, `{id}/invites`, `{id}/candidates`, `{id}/requests/{ref}`, `{id}/census`, `{id}/workshop`, `{id}/close`, `{id}/approval`, `{id}/baseline`, `{id}/baselines`.
- `demand_ai_impacts.go` e `demand_ai_intake.go` (prefissi `/api/v1/demand/requests/{ref}/ai-impacts` e `…/ai-intake`): proposte AI su impatti e rischio all'ingresso, e `POST /api/v1/ai/backtest/impacts` (solo amministratore).

Lavoro periodico: solleciti della campagna, `Campaigns.RunReminders` (`campaign_reminders.go`), avviato in `cmd/regia/serve.go` con `intervals.DemandCampaign`; avvisa sette giorni e un giorno prima di ogni scadenza chi è stato invitato per quel gruppo e il demand management (una riga in `demand_campaign_reminders` per scadenza e anticipo). Agganci in `Register` (`demand.go`): `eng.Guard("estimate")` e `eng.Guard("sponsor")` per i passaggi, `eng.Facts`, `eng.ContentLock`, `eng.DescribeDate`, `eng.DescribeFacts`.

## Permessi

- `element.write`, `request.open` o `portal.submit` per aprire una richiesta (`request_units.go`); `element.read` per leggere e vedere le campagne.
- `demand.campaigns` (`rbac.DemandCampaigns`, ruolo «Gestore delle campagne»): gestire le campagne (`canManage` in `campaign.go`). Il ruolo nasce assegnato al gruppo «Demand management»; il permesso lo ha anche chi ha `portfolio.admin`.
- Coinvolgere un team (`/api/v1/involve`) richiede `architecture.write` o `tenant.admin`.
- Azioni nel registro: `demand.update`, `demand.settings`, `demand.estimate_over_approved`, `org_unit.create`.
- `tenant.admin` ha `*` e passa ogni controllo: quando supera una regola che a un'altra persona direbbe di no, agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Il lavoro dei solleciti è misurato con `telemetry.Job(ctx, "campaign_reminders")`: compaiono le serie `regia_job_*` con etichetta `worker="campaign_reminders"`. Per il resto valgono le metriche HTTP e del database di `docs/observability.md`.

## Configurazione

- `REGIA_DEMAND_CAMPAIGN_INTERVAL` (predefinito 1 ora): intervallo dei solleciti della campagna; zero li disattiva. `REGIA_WORKERS=off` ferma tutti i lavori periodici.
- Impostazioni dell'organizzazione in `demand_settings` (per esempio quali dati si cambiano in portafoglio).

## Prove

- Unitarie: `go test ./internal/modules/demand/...`
- D'integrazione: `go test -tags devtools -run '^(TestDemandVerticalSlice|TestCensusCampaignAndDeadlines|TestCampaignClosureAndBaseline|TestDemandDataAfterCreation|TestBudgetVistoDaChiDecide|TestInvolveATeam|TestDemandEstimateRange|TestRequestEstimatesAreCleared|TestBudgetLinkOptions|TestReturnToRequest)$' ./internal/itest`
- Dal browser: `web/e2e/demand/` (per esempio `triage.spec.ts`, `approval.spec.ts`, `involve-team.spec.ts`).

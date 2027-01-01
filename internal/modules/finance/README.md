# Budget e costi

L'area tiene tutto ciò che riguarda il denaro: esercizi fiscali, categorie e fonti di finanziamento, versioni del budget con approvazione, trasferimenti, il budget gerarchico per unità e periodi (stanziamenti, ripartizione, chiusura), voci di costo, ore con tariffe, valute con cambi storici, totali per richiesta ed earned value. Non contiene il processo di approvazione in sé (`internal/engine/approval`), la richiesta di demand e il suo ciclo (`internal/modules/demand`), né i progetti e il loro piano (`internal/modules/projects`). Note di sviluppo: [docs/development/finance.md](../../../docs/development/finance.md), [docs/development/fiscal-year.md](../../../docs/development/fiscal-year.md), [docs/development/budget-link.md](../../../docs/development/budget-link.md); API: [docs/budget-api.md](../../../docs/budget-api.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/finance/internal/{budgetsql,allocsql,structuresql}/*.sql`.

- Esercizi, categorie, fonti, cambi, impostazioni → `fiscal_years`, `cost_categories`, `funding_sources`, `exchange_rates`, `finance_settings`. Categorie, fonti e cambi si scrivono nel pacchetto `registries`.
- Budget di richiesta e di progetto → `budgets` e `budget_lines`, con `budget_transfers` per i trasferimenti tra righe e `project_budget_returns` per la restituzione; `portfolio_settings` letta per l'esercizio di portafoglio.
- Budget gerarchico → `budget_periods`, `budget_allocations`, `budget_movements`, `allocation_transfers`, `budget_closures`, con `org_units` e `unit_members`.
- Costi e ore → `cost_entries`, `work_logs`, `rates`, `cost_rollups`; import CSV in `import_profiles` e `import_runs`.
- Earned value → `ev_snapshots`, con `ext_project`.
- Letti: `elements`, `ext_demand`, `ext_impact`, `delivery_impacts`, `project_requests`, `members`, `roles`, `approval_requests`, `approval_steps`, `approval_policies`, `governance_bodies`.

## Flussi principali

- **Budget di una richiesta e approvazione:** `internal/api/finance/finance.go` (`createBudget`, `saveBudgetLines`, `submitBudget`), `internal/modules/finance/budget.go`, `chain.go` (catena unica con la richiesta), `approved_amount.go`.
- **Soldi chiesti in più per un lavoro approvato:** `internal/api/finance/budget_asks.go`, `asks` (`budget_asks`): la nuova versione scritta per conto di chi non scrive i budget.
- **Budget gerarchico e chiusura del periodo:** `internal/api/finance/budget.go`, `internal/modules/finance/alloc.go`, `areas.go` (divisione dell'anno), `alloc_transfers.go` e `alloc_ask.go` (spostamenti e richieste di altri soldi), `closing.go` (chiusura), `refund.go`.
- **Costi, ore e import CSV:** `internal/api/finance/finance.go` (`createCost`, `createWorkLog`, `previewImport`, `confirmImport`), `internal/modules/finance/costs.go`, `importprofile` (mappature salvate), `internal/importcosts`, `import_hours.go`, `internal/importsheet`.
- **Totali, sforamenti ed earned value:** `internal/api/finance/finance.go` (`/ev`), `internal/modules/finance/totals.go`, `overrun.go`, `ev.go`.

## Punti d'ingresso

Rotte in `internal/api/finance/` (le `finance.*` richiedono `finance.read`; le scritture `finance.write`):

- `finance.go` (`/api/v1/finance/…`, con `/ev` delle richieste): `overview`, `settings`, `fiscal-years`, `categories`, `funding-sources`, `exchange-rates`, `budgets` (con `lines`, `submit`), `transfers` (anche `preview`), `costs`, `work-logs` (anche `recompute`), `rates`, `import-profiles`, `imports` (anche `confirm`, `rollback`), `projects`; `GET /api/v1/demand/requests/{ref}/finance`; `GET|PUT /api/v1/demand/requests/{ref}/ev` e `POST …/ev/snapshots`.
- `budget.go`: unità e persone `/api/v1/org/units…`, `/api/v1/org/people`, `/api/v1/org/import/{preview,confirm}`; budget gerarchico `/api/v1/budget/{settings,periods,tree,allocations,transfers,element-allocations}`, con apertura, chiusura e annullo dei periodi; `PUT /api/v1/finance/budgets/{id}/allocation`.
- `budget_amount.go`: `PUT /api/v1/approvals/steps/{id}/approved-amount`.
- `budget_asks.go`: `GET /api/v1/elements/{ref}/budget-asks`, `POST /api/v1/finance/budget-asks/{id}/{send,close}`, `GET /api/v1/approvals/steps/{id}/budget-ask`.
- `budget_approvals.go`: `GET /api/v1/approvals/steps/{id}/budget`.

Lavori periodici: `finance.RunDaily` (`ev.go`), avviato da `cmd/regia/serve.go` con `intervals.EarnedValue`: un minuto dopo l'avvio e poi ogni 24 ore aggiorna le fotografie dell'earned value e lancia gli avvisi di fine periodo del budget. Agganci in `Register` (`finance.go`): `ap.OnClose(subjectBudget, …)` e `ap.OnClose(subjectTrans, …)` alla chiusura delle approvazioni di budget e di trasferimento, più i «preparatori» dei passi (`approval.RegisterPreparers`).

## Permessi

- `finance.read` (`rbac.FinanceRead`): leggere tariffe, costi e budget (apre l'area finanza); ruoli «Finanza» e «Auditor».
- `finance.write` (`rbac.FinanceWrite`): budget, tariffe, import dei costi, stanziamenti; ruolo «Finanza» (`CanGovern`: anche `tenant.admin`).
- Il responsabile di un'unità vede e muove il budget dei nodi che gestisce anche senza `finance.write` (`actorScope` in `alloc.go`).
- Azioni nel registro, per esempio `budget.create`, `budget.submit`, `budget.approve`, `budget.transfer`, `budget.period.close`, `cost.create`, `work_log.create`, `rate.delete`, `import.confirm`, `org.import`.
- `tenant.admin` ha `*` e passa ogni controllo: quando supera una regola che a un'altra persona direbbe di no, agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Lavori misurati con `telemetry.Job`: `earned_value` e `budget_alerts` compaiono nelle serie `regia_job_*` con etichetta `worker`. Per il resto valgono le metriche HTTP e del database di `docs/observability.md`.

## Configurazione

- `REGIA_EARNED_VALUE_INTERVAL` (predefinito 24 ore): intervallo del lavoro giornaliero; zero lo disattiva. `REGIA_WORKERS=off` ferma tutti i lavori.
- Impostazioni dell'organizzazione in `finance_settings` (valuta base, soglie di avviso, esercizio e base del portafoglio, categoria del lavoro) via `PUT /api/v1/finance/settings` e `PUT /api/v1/budget/settings`.

## Prove

- Unitarie: `go test ./internal/modules/finance/...`
- D'integrazione: `go test -tags devtools -run '^(TestFinance|TestBudgetOrganization|TestBudgetCommitment|TestAreasDraftAssignAndDivide|TestAreasKeepThresholdOnceAssigned|TestAskMoreMoneyGoesUp|TestBudgetClosure|TestBudgetEndOfPeriodAlerts|TestBudgetTransfers|TestBudgetApprovesLowerAmount|TestChainDefaultTogether|TestBudgetCeilingFiscalYear|TestBudgetATranche|TestFundingSources|TestImportOre)$' ./internal/itest`
- Dal browser: `web/e2e/governance/budget-*.spec.ts` (per esempio `budget-tree.spec.ts`, `budget-chain.spec.ts`) e `web/e2e/governance/admin-budget.spec.ts`.

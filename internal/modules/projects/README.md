# Progetti

Il modulo `projects` è il progetto sopra le epiche: la richiesta dice perché e quanto, il progetto come, quando e chi, l'epic cosa fa un team. Contiene il piano (fasi con cancello, work package, attività, milestone), i numeri del progetto, le baseline con le change request, le tolleranze, le dipendenze tra progetti, i work package dei fornitori (contratto, SAL, deliverable), i programmi di progetti, le tranche di budget e le condizioni d'avvio. Il progetto è un elemento di tipo `project` del motore unico, nello spazio `PRJ`. Non contiene il motore di pianificazione (`internal/modules/planning`), gli status report e il portale (`report`), il budget e i costi (`finance`) né il lavoro dei team (`work`). Guida: [docs/development/projects.md](../../../docs/development/projects.md).

## Entità e tabelle

- Progetto (`elements` + `ext_project`): modello di consegna, programma, tolleranze proprie. Richieste confluite (`project_requests`), ruoli (`project_roles`, `role_assignments`), impostazioni (`project_settings`), schede preliminari (`project_briefs`).
- Fasi (`plan_phases`, con cancello e richiesta di approvazione), work package (`ext_work_package`), attività (`ext_plan_activity`), milestone (`ext_milestone`), avanzamento storicizzato (`ext_plan_progress`). Le date stanno in `elements`, le dipendenze in `relations`.
- Baseline (`plan_baselines`, `plan_baseline_items`) e change request (`ext_change_request`, con `approval_requests`, `approval_steps`): scritte dal modulo.
- Dipendenze tra progetti (`project_dependencies`), collegamenti agli impatti (`project_impact_links`), conflitti sull'applicazione (`plan_conflicts`): letti e scritti.
- Fornitori: SAL (`ext_progress_claim`), deliverable (`ext_deliverable`), contratti ICT (`ict_contracts`, in lettura).
- Tranche di budget (`project_budget_tranches`); lettura di `budgets`, `budget_lines`, `cost_rollups`, `work_logs`, `status_reports`.
- Modelli di piano (`plan_templates`) e processi (`process_definitions`, `process_versions`): letti.

Le query sono in `internal/projectsql`, `internal/itemssql`, `internal/changesql` e `internal/suppliersql`. I modelli di partenza (tipi, campi, processo) sono in `starter/*.json`.

## Flussi principali

- **Creare un progetto (da zero o da una richiesta approvata):** `internal/api/projects/routes.go` → `internal/api/projects/projects.go` → `create.go` (`CreateProject`, `FromRequest`) → `internal/projectsql`.
- **Modificare il piano (voci, date, dipendenze):** `internal/api/projects/projects.go` → `items.go` (`CreateItem`, `Schedule`, `SetDependencies`, `AutoPlan`) → `internal/modules/planning/graph.go` (`Scheduler`) → `internal/itemssql`.
- **Baseline e change request:** `internal/api/projects/projects_amendments.go` e `projects.go` → `baseline.go` (`CreateBaseline`), `changes.go` (`CreateChangeRequest`, `SubmitChangeRequest`) → `tolerance.go` → `internal/changesql`.
- **Work package del fornitore:** `internal/api/projects/projects.go` → `supplier.go` (`CreateClaim`, `DecideClaim`, `CreateDeliverable`, `DecideDeliverable`) → `supplier_payload.go` → `internal/suppliersql`.
- **Numeri e panoramica:** `internal/api/projects/projects.go` (`projectPlan`, overview) → `progress.go` (`Numbers`) → `plan.go`, `part_dashboard.go`.

## Punti d'ingresso

Rotte registrate da `internal/api/projects/routes.go` (`projects.go`, `projects_amendments.go`, `projects_part.go`, `projects_tranche.go`, `projects_stalled.go`, `projects_documents.go`, `project_briefs.go`, `project_scenario.go`, `open_conditions.go`):

- Progetto (`/api/v1/projects`): elenco, creazione, `{ref}/plan`, `plan/auto`, `plan/scenario`, `plan/suggest`, `overview`, `settings`, `tolerance`, `deadline`, `requests`, `request-candidates`, `held-parts`, `tranches`, `program`, `incoming`, `portfolio`, `by-application`, `documentation-sheet`, `brief`.
- Voci del piano (`/api/v1/plan-items/{id}`): lettura, modifica, `schedule`, `dependencies`, `progress`, `epic`/`epics`, `part` e `part/board`, `supplier`, `claims`, `deliverables`, `contracts`; `GET /api/v1/project-parts/mine`.
- Fasi (`/api/v1/plan-phases/{id}`): modifica, `gate`, `waiver`.
- Baseline e change request (`/api/v1/plan-baselines`, `/api/v1/change-requests/{id}` con `submit` e `withdraw`).
- Fornitori (`/api/v1/progress-claims/{id}`, `/api/v1/deliverables/{id}`: `decision`, `deliver`, `revoke`) e programmi (`/api/v1/programs`).
- Dalla richiesta: `GET|POST /api/v1/demand/requests/{ref}/project`; `GET /api/v1/elements/{ref}/open-conditions`.

Il modulo non ha lavori periodici propri né agganci diretti agli eventi del nucleo. Le fotografie giornaliere dell'earned value (`finance.RunDaily`) e i promemoria dei report (`report`) leggono i suoi dati.

## Permessi

- `projects.plan`: pianifica ogni progetto e decide su SAL e deliverable; lo ha chi ha `portfolio.admin` (ruolo `portfolio_manager`). Definito in `internal/platform/rbac/projects.go`.
- Sul singolo progetto pianifica chi ha un ruolo con la capacità «plans» (di partenza PM e PMO), chi ha la delega sul processo (`process.admin`, `tenant.admin`, responsabile del processo) e, per compatibilità, chi ha `element.write` insieme a un ruolo sul progetto (`canPlan` in `projects.go`).
- Accettare, respingere o annullare SAL e deliverable: PM e PMO del progetto o `projects.plan` (`canDecide`); dichiara il contatto del fornitore.
- Il responsabile di una voce aggiorna avanzamento e date del suo perimetro (`canUpdateItem`).
- `element.read`: legge piano e numeri; budget e costi solo con i permessi di `finance`.
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)): per esempio lo scavalcamento di un cancello di fase.

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna variabile d'ambiente. Impostazioni dell'organizzazione in `project_settings` (modello e processo di partenza, creazione automatica dal demand, programmi, metodo di avanzamento, tolleranze in giorni e in percentuale di budget, tranche di budget) e ruoli del progetto in `project_roles`; si modificano da **Configurazione → Progetti**.

## Prove

- Unitarie: `go test ./internal/modules/projects/... ./internal/api/projects/...`
- Integrazione: `go test -tags devtools -run '^(TestProjects|TestProjectBaselines|TestProjectsAmendments|TestProjectStep5|TestProjectStep6|TestProjectSuppliers|TestManageableProjects|TestGovernanceProjects|TestProjectProjectTab)$' ./internal/itest`
- Browser: `web/e2e/projects/` (per esempio `projects.spec.ts`, `projects-baseline.spec.ts`, `projects-suppliers.spec.ts`).

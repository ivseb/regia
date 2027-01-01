# Da fare

Il pacchetto `internal/modules/todo` raccoglie le letture della pagina «Da fare»: il contesto delle decisioni (punteggio, posizione in graduatoria, budget, cosa manca), gli impatti dei team, le settimane di tempo, le scadenze e le voci delle sezioni (richieste da far avanzare, progetti fermi, SAL e proposte, documenti, test, riserve). Le regole su chi decide stanno nel nucleo (`internal/engine`, `internal/engine/approval`); qui ci sono solo le query che riempiono le schede. La composizione della pagina, gli avvisi dell'organizzazione e le azioni pronte stanno in `internal/api/todo`. Non scrive dati propri.

## Entità e tabelle

Tutte in sola lettura, per comporre le sezioni:

- Passi di approvazione e organi (`approval_requests`, `approval_steps`, `approval_policies`, `approval_policy_versions`, `governance_bodies`, `governance_body_members`, `governance_body_groups`, `meetings`, `meeting_items`, `meeting_bookings`, `meeting_proposals`).
- Richieste e progetti (`elements`, `project_requests`, `delivery_impacts`, `plan_phases`, `ext_work_package`, `ext_milestone`, `ext_deliverable`, `ext_plan_activity`, `ext_change_request`, `request_closures`, `release_plans`).
- Ruoli e persone (`role_assignments`, `roles`, `members`, `org_units`, `unit_members`).
- Conformità e rischi (`ext_risk`, `ext_exception`, `ext_requirement`, `ext_evidence`, `ext_bia`, `ext_review`, `findings`, `vuln_exceptions`, `gate_overrides`).
- Lavoro e tempo (`work_logs`, `timesheets`, `test_sets`, `test_set_items`, `status_reports`, `status_report_schedules`) e budget (`budgets`, `allocation_transfers`).
- Notifiche (`notifications`) e stati (`options`, `spaces`, `element_types`).

Le query sono in `internal/todosql` (`tasks.sql`, `decisions.sql`, `decision_context.sql`, `requests.sql`, `stalled.sql`, `budget.sql`).

## Flussi principali

- **Decisioni e passi da firmare:** `internal/api/todo/routes.go` → `internal/api/todo/todo.go` (`todo`) → `decision_queries.go`, `decision_context.go` → `internal/todosql/decisions.sql`.
- **Sezioni «Da fare» per ruolo:** `internal/api/todo/todo_sections.go`, `todo_tasks.go` → `section_queries.go`, `task_queries.go` → `internal/todosql/tasks.sql`.
- **Cose ferme e attese:** `internal/api/todo/todo_stalled.go`, `todo_waiting.go`, `todo_canceled_project.go` → `stalled_queries.go`, `canceled_project_queries.go` → `internal/todosql/stalled.sql`.
- **Budget e chiusure:** `internal/api/todo/todo_budget.go`, `todo_closing.go`, `todo_money.go` (soldi chiesti in più da mandare alla firma, soldi fermi dopo un annullo, giorni da mettere nel piano) → `budget_queries.go`, `closing_queries.go`, `money_queries.go` → `internal/todosql/budget.sql`.
- **Avvisi dell'organizzazione e azioni pronte:** `internal/api/todo/org_notices.go`, `ready_actions.go` (logica nel nucleo e nei moduli chiamati).

## Punti d'ingresso

Rotte in `internal/api/todo/` (registrate da `routes.go`):

- `GET /api/v1/todo`, `GET /api/v1/todo/count`, `GET /api/v1/todo/born-epics/{ref}` (`todo.go`).
- `GET /api/v1/me/silenced`, `PUT|DELETE /api/v1/me/silenced/{id}`: voci messe a tacere; `GET /api/v1/me/profile`.
- `GET /api/v1/me/todo-elsewhere`, `GET /api/v1/me/where` (`org_da_fare.go`, `org_dove.go`): cose da fare e perimetro in altre organizzazioni.
- `GET /api/v1/projects/{ref}/supplier-waiting`, `POST /api/v1/elements/{ref}/budget-ask`.
- `/api/v1/org-notification-rules` (elenco, creazione, `PUT|DELETE {id}`): avvisi dell'organizzazione ([docs/org-notices.md](../../../docs/org-notices.md)).
- `POST /api/v1/ready-actions/{name}` e `.../preview`: azioni pronte ([docs/ready-actions.md](../../../docs/ready-actions.md)).

Nessun lavoro periodico proprio né aggancio agli eventi del nucleo.

## Permessi

- La lettura di «Da fare» è per ogni persona dell'organizzazione e mostra solo ciò che la riguarda: cosa si vede dipende da `element.read`, da `element.write` (tempo e voci da lavorare), da `finance.read` (dati di budget) e dai permessi di modulo (per esempio `incident.manage`, `privacy.write`, `release.manage`, `devsecops.admin` per le sezioni dedicate).
- Avvisi dell'organizzazione e azioni pronte: i permessi li decide il motore (`CanConfigure` sul processo o sul modello interessato); le azioni pronte controllano il permesso di ogni passo.
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna variabile d'ambiente. Il numero massimo di voci per sezione è fisso (`todoLimit` in `internal/api/todo/todo.go`).

## Prove

- Unitarie: `go test ./internal/modules/todo/... ./internal/api/todo/...`
- Integrazione: `go test -tags devtools -run '^(TestDaFare|TestTodoRequestsToAdvance|TestTodoProjectsSALAndProposals|TestTodoDocuments|TestTodoComplianceAndDeadlines|TestTodoSecurityTestBIA|TestTodoCancelledProjectAsksNothing|TestRequestStalledOnBudget|TestOrganizationAlerts|TestReadyActionsDemand)$' ./internal/itest`
- Browser: `web/e2e/work/todo-sections.spec.ts`, `web/e2e/work/todo-role.spec.ts`, `web/e2e/work/todo-useful.spec.ts`, `web/e2e/devsecops/ready-actions.spec.ts`.

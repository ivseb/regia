# Continuità operativa

L'area gestisce le BIA per capability, il confronto tra RTO/RPO richiesti e dichiarati, le incoerenze lungo il grafo, i piani di continuità e i test di resilienza. Non contiene il catalogo di applicazioni e capacità (`internal/modules/architecture`), i contratti dei fornitori ICT (`internal/modules/risk`) né le pagine dei piani (`internal/modules/knowledge`). Il modulo è spento di partenza: si accende in Configurazione → Moduli. Note di sviluppo: [docs/development/continuity.md](../../../docs/development/continuity.md); guida: [docs/continuity.md](../../../docs/continuity.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/continuity/internal/continuitysql/*.sql`.

- BIA → elemento di tipo `bia` (`elements`, `element_types`, spazio `ARC`) con estensione `ext_bia`; le versioni approvate in `bia_versions`; i compilatori in `bia_preparers`.
- Test di resilienza → elemento `resilience_test` con estensione `ext_resilience_test`.
- Configurazione (scale, orizzonti, tipi di test, soglie) → `continuity_settings` e `continuity_settings_versions`.
- Piano di continuità → pagina di `kb_pages` collegata con `relations` (relazione `continuity_plan_for`, tipi in `relation_types`).
- Letti: `ext_application` (RTO e RPO dichiarati), `ext_capability`, `ict_contracts` (impegni dei fornitori), `org_units`, `members`, `roles`, `options`, `process_definitions`; `problem_links` per i problemi collegati.

## Flussi principali

- **Compilare e approvare una BIA:** `internal/api/continuity/continuity.go` (`contCreateBIA`, `contUpdateBIA`, `contApproveBIA`), `internal/modules/continuity/bia.go`, `model.go`; l'ingresso in «Approvata» congela la versione tramite `afterTransition`.
- **Incoerenze e cruscotto:** `internal/api/continuity/continuity.go` (`contOverview`, `contGraph`), `internal/modules/continuity/issues.go`, `views.go`, `facts.go`.
- **Test di resilienza:** `internal/api/continuity/continuity.go` (`contCreateTest`, `contUpdateTest`), `internal/modules/continuity/tests.go`.
- **Piani e configurazione:** `internal/api/continuity/continuity.go` (`contLinkPlan`, `contSaveSettings`, `contSetup`), `internal/modules/continuity/settings.go`, `provision.go` (preparazione del modulo, con `starter/`).

## Punti d'ingresso

Rotte in `internal/api/continuity/continuity.go` (prefisso `/api/v1/continuity`):

- `GET|PUT /settings`, `GET /settings/versions`, `POST /setup`: configurazione e preparazione del modulo.
- `GET /overview`, `GET /graph`, `GET /applications/{ref}`, `GET /capabilities/{ref}`: cruscotto e viste.
- `GET|POST /bia`, `GET|PUT /bia/{ref}`, `POST /bia/{ref}/approve`.
- `GET|POST|DELETE /plans`: collegamento dei piani.
- `GET|POST /tests`, `GET|PUT /tests/{ref}`.

Lavori periodici: nessuno. Agganci in `Register` (`continuity.go`): `eng.OnTransition(s.afterTransition)` per congelare la BIA approvata e `problems.RegisterKind(KindProblem, …)` per i problemi di continuità (`problems.go`). Il collettore di evidenze `continuity.test` alimenta la conformità (`internal/modules/grc`).

## Permessi

- `continuity.write` (`rbac.ContinuityWrite`): BIA in bozza, test, collegamento dei piani.
- `continuity.approve` (`rbac.ContinuityApprove`): approvare la BIA.
- `continuity.admin` (`rbac.ContinuityAdmin`): configurazione e preparazione del modulo.
- `element.read` per leggere. Di serie i tre permessi di continuità sono nel ruolo «Responsabile della continuità» (`continuity_manager`).
- Azioni nel registro: `continuity.bia.create`, `continuity.bia.update`, `continuity.bia.approve`.
- `tenant.admin` ha `*` e passa ogni controllo: può approvare una BIA d'ufficio con motivazione (`engine.ActsAsAdmin` in `bia.go`) e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

Nessuna variabile d'ambiente. Il modulo `continuity` va acceso per l'organizzazione (`PUT /api/v1/tenant/modules`, `internal/api/shared/modules.go`); senza, le rotte rispondono 404. Scale, orizzonti, tipi di test e soglie stanno in `continuity_settings`.

## Prove

- Unitarie: `go test ./internal/modules/continuity/...`
- D'integrazione: `go test -tags devtools -run '^(TestContinuity)$' ./internal/itest`
- Dal browser: `web/e2e/governance/continuity.spec.ts`

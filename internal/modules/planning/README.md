# Pianificazione

Il modulo `planning` mette nel tempo le richieste: piano degli impatti con date e dipendenze, spostamenti a cascata, piano automatico, roadmap del portafoglio e carico dei team. Offre anche il motore di pianificazione (`Scheduler`) che `projects` riusa per il piano dei progetti.
Non contiene il piano dei progetti (work package, fasi, baseline: è in [`projects`](../projects/README.md)), né il lavoro di team (board, sprint: è in [`work`](../work/README.md)).

## Entità e tabelle

- Richiesta (`elements` di tipo richiesta, con `start_at` e `due_at` in giorni interi): letta e, per lo spostamento, scritta; stato in `options`.
- Impatto di consegna (`delivery_impacts`): la parte di una richiesta affidata a un team, con stima in giorni; legato a un `elements` che porta le date. Letto e scritto.
- Dipendenze tra impatti (`relations`, `relation_types`): lette per il grafo e il calcolo a cascata.
- Team e capacità (`org_units`, `unit_members`): letti per il carico settimanale.
- Assenze (`member_absences`): lette per ridurre la capacità del team.
- Domanda esterna (`ext_demand`): letta nella roadmap.
- Collegamento richiesta–progetto (`project_requests`) e spazi (`spaces`): letti per comporre le finestre della roadmap.
- Registro di audit: scritto con le azioni `plan.window` e `plan.update` a ogni spostamento.

Le query sono in `internal/planboardsql` (`plan.sql`, `load.sql`, generate da sqlc). Le colonne sono nel [catalogo delle tabelle](../../../docs/schema.md).

## Flussi principali

- **Leggere il piano di una richiesta:** `internal/api/planning/routes.go` → `internal/api/planning/planning.go` (`getPlan`) → `planning.go` (`GetPlan`, `tasks`) → `graph.go` → `internal/planboardsql/plan.sql`.
- **Spostare un impatto o una richiesta (con cascata):** `internal/api/planning/routes.go` → `internal/api/planning/planning.go` (`schedule`, `shiftRequest`) → `planning.go` (`Schedule`, `ShiftRequest`, `save`) → `graph.go` (`cascade`) → `internal/planboardsql/plan.sql`.
- **Piano automatico:** `internal/api/planning/planning.go` (`autoPlan`) → `planning.go` (`AutoPlan`) → `graph.go` (`Scheduler.Auto`, `topo`).
- **Carico dei team:** `internal/api/planning/planning.go` (`teamLoad`) → `planning.go` (`Load`) → `absences.go` → `internal/planboardsql/load.sql`. La cabina di portafoglio usa `control_room.go` (`PortfolioLoad`).

## Punti d'ingresso

Rotte in `internal/api/planning/routes.go`:

- `GET /api/v1/demand/requests/{ref}/plan`: piano della richiesta.
- `POST /api/v1/demand/requests/{ref}/plan/auto`: piano automatico (`replan`, `from`).
- `PUT /api/v1/demand/requests/{ref}/schedule`: sposta l'intera finestra della richiesta.
- `PUT /api/v1/impacts/{id}/schedule`: sposta un impatto, con cascata di default.
- `GET /api/v1/demand/roadmap`: roadmap delle richieste (cache di 5 secondi); `?closed=true` include le chiuse.
- `GET /api/v1/teams/load`: carico dei team tra `from` e `to`.

`PortfolioLoad` è chiamato da `internal/api/governance/control_room.go`. Nessun lavoro periodico né aggancio agli eventi del nucleo.

## Permessi

- Le letture richiedono `element.read` e rispettano la visibilità degli elementi (anche quelle riservate).
- Per modificare il piano (`canPlan` in `planning.go`) serve poter scrivere la richiesta (`element.write` secondo le regole del nucleo) oppure avere sulla richiesta uno dei ruoli `demand_manager`, `pmo`, `project_manager`, `architect`, `technical_analyst`.
- `tenant.admin` passa ogni controllo: l'azione è d'ufficio, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).
- Di serie `element.write` lo hanno `editor`, `architect`, `portfolio_manager` e gli altri ruoli di sistema elencati in `internal/platform/rbac/rbac.go`.

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna. Il calendario dei giorni lavorativi viene da `internal/platform/calendar`.

## Prove

- Unitarie: `go test ./internal/modules/planning/...`
- Integrazione: `go test -tags devtools -run '^(TestPlanning)$' ./internal/itest`
- Browser: nessuna cartella dedicata in `web/e2e/`.

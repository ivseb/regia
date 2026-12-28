# Architettura

L'area tiene il catalogo di architettura: applicazioni, asset logici, team, capacità, tecnologie, dipendenze, diagrammi (anche C4) e gli impatti tecnici di una richiesta. Non contiene gli elementi generici (`internal/engine`), la revisione degli accessi alle applicazioni (`internal/modules/access`) né le vulnerabilità e i servizi di rilascio (`internal/modules/devsecops`). Note di sviluppo: [docs/development/enterprise-architecture.md](../../../docs/development/enterprise-architecture.md); fonti delle applicazioni: [docs/application-sources.md](../../../docs/application-sources.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/architecture/internal/archsql/*.sql`.

- Applicazione, asset logico, capacità, impatto → elementi in `elements` con le estensioni `ext_application`, `ext_logical_asset`, `ext_capability`, `ext_impact`; i tipi stanno in `element_types` (modelli iniziali in `starter/*.json`).
- Team → `org_units` (sotto-unità con responsabile); gli spazi di lavoro in `spaces`.
- Tecnologie → `technologies`, collegate alle applicazioni da `application_technologies`; classificazione TIME e ciclo di vita in `ext_application`.
- Dipendenze → `relations` con i tipi in `relation_types`.
- Diagrammi → `diagrams`, `diagram_refs`, `diagram_revisions`.
- Impatti di una richiesta → `scope_impacts`, `delivery_impacts`.
- Impostazioni e etichette → `ea_settings`, `criticality_labels`.
- Letti: `members`, `roles`, `role_assignments`, `groups`, `options`, `services`, `process_definitions`.

## Flussi principali

- **Catalogo delle applicazioni:** `internal/api/architecture/architecture.go`, `internal/modules/architecture/service.go` (`CreateApplication`, `UpdateApplication`), `import.go` (import CSV), `internal/modules/architecture/internal/archsql/`.
- **Dipendenze e grafo:** `internal/api/architecture/architecture_ea.go`, `internal/modules/architecture/dependency.go`, `graph.go` (`Graph`, `Impact`), `reach.go` (`Reach`: dove arriva un cambiamento, per la Discovery), `census.go` (`Census`: una scheda per applicazione, per il documento della Discovery).
- **Diagrammi C4 e proposte:** `internal/api/architecture/architecture_ea.go`, `internal/modules/architecture/c4.go` (`GenerateC4`), `diagram.go`, `proposals.go`.
- **Analisi tecnica di una richiesta:** `internal/api/architecture/architecture.go` (`analysis`, `createImpact`), `internal/modules/architecture/impacts.go`, `impacts_order.go`, `impact_action.go`.

## Punti d'ingresso

Rotte in `internal/api/architecture/`:

- `architecture.go`: `GET|POST /api/v1/architecture/assets`, `POST|DELETE …/assets/{id}/components[/{app}]`, `GET|POST /api/v1/architecture/applications`, `POST …/applications/import`, `PATCH …/applications/{id}`; analisi di una richiesta `GET /api/v1/demand/requests/{ref}/analysis`, `POST|DELETE …/assets`, `POST …/impacts`, `PUT …/impacts/order`, `PATCH /api/v1/impacts/{id}`.
- `architecture_ea.go` (prefisso `/api/v1/architecture`): `settings`, `capabilities` (con `links`), `relation-types`, `relations`, `graph`, `impact/{ref}`, `profile/{ref}`, `applications/{ref}/time` e `…/technologies`, `technologies`, `rationalization`, `diagrams` (anche `diagrams/c4`, `diagrams/{id}/actions`), `related-diagrams/{ref}`, `catalog/export`, `catalog/import`.
- `criticality.go`: `GET|PUT /api/v1/architecture/criticality-labels`.
- `team_archive.go`: `GET|POST /api/v1/teams`, `PATCH /api/v1/teams/{id}`, `GET /api/v1/teams/archived`, `POST /api/v1/teams/{id}/archive`.

Lavori periodici: nessuno. Agganci al nucleo: `Register` in `service.go` ascolta `eng.OnTransition(s.impactWithdrawn)` e pubblica l'evento `architecture.application_sla_change` (`EventAppSLAChange`), che `internal/modules/devsecops` usa per ricalcolare le scadenze.

## Permessi

- `architecture.write` (`rbac.ArchWrite`, `PermWrite`): scrivere catalogo, asset, applicazioni, team e composizione. Di serie lo ha il ruolo «Architetto» (`architect`).
- `element.read` e `element.write`: leggere e modificare gli elementi del catalogo che l'utente vede.
- L'analisi tecnica di una richiesta spetta anche ai ruoli sulla richiesta `demand_manager`, `pmo`, `project_manager`, `architect`, `technical_analyst` (`analystRoles` in `service.go`).
- Azioni nel registro: `application.import`, `architecture.import`.
- `tenant.admin` ha `*` e passa ogni controllo: quando supera una regola che a un'altra persona direbbe di no, agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

Nessuna variabile d'ambiente. Il comportamento si regola nell'organizzazione con le impostazioni del catalogo (`ea_settings`, via `PUT /api/v1/architecture/settings`) e le etichette di criticità.

## Prove

- Unitarie: `go test ./internal/modules/architecture/...`
- D'integrazione: `go test -tags devtools -run '^(TestArchitectureAndImpacts|TestEnterpriseArchitecture|TestC4DiagramsSources|TestApplicationEdit|TestApplicationAccess|TestScopeImpactsAndProposals)$' ./internal/itest`
- Dal browser: `web/e2e/architecture/` (per esempio `arch-area.spec.ts`, `arch-c4.spec.ts`).

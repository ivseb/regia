# Passaggio di consegne

L'area elenca ciò che resterebbe senza responsabile quando una persona viene sospesa (ruoli sugli elementi, controlli, passi di approvazione, organi, team, spazi, unità, incarichi su unità, deleghe della configurazione, sostituzioni) e il lavoro aperto assegnato a lei (attività e altri elementi, condizioni di approvazione, vulnerabilità, test da eseguire, richieste di audit), e passa a un'altra persona ciò che si può riassegnare con una scrittura diretta. Non contiene la sospensione della persona né la gestione di ruoli e gruppi (`internal/platform/admin`), né la riassegnazione di un singolo passo fermo (`internal/engine/approval`). Note correlate: [docs/development/reassign-step.md](../../../docs/development/reassign-step.md), [docs/development/substitutes.md](../../../docs/development/substitutes.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/handover/internal/handoversql/*.sql` (`items.sql` per l'elenco, `moves.sql` per gli spostamenti, più `apply_queries.go`).

- Ruoli sugli elementi e incarichi → `role_assignments`, `roles`, `elements`, `element_types`.
- Passi di approvazione → `approval_steps`, `approval_step_assignees`, `approval_step_members`, `approval_requests`.
- Organi → `governance_bodies`, `governance_body_members`.
- Controlli → `ext_control`; unità e spazi → `org_units`, `spaces`.
- Deleghe e configurazione → `delegations`, `config_assignments`.
- Lavoro aperto → `elements` (`assignee_id`), `approval_conditions`, `findings`, `test_set_items`, `grc_audit_requests`.
- Persone → `members`.

## Flussi principali

- **Elencare le consegne:** `internal/api/handover/handover.go` (`adminHandover`), `internal/modules/handover/handover.go` (`Load`), `internal/modules/handover/internal/handoversql/items.sql`.
- **Applicare il passaggio:** `internal/api/handover/handover.go` (`adminHandoverApply`), `internal/modules/handover/apply_queries.go` (`Reassign`, `MoveBodies`, `MoveConfigOwners`, `MoveAssignments`), `internal/api/handover/open_work.go` per attività, condizioni e vulnerabilità, registrazione nel registro `member.handover`.

## Punti d'ingresso

Rotte in `internal/api/handover/handover.go`:

- `GET /api/v1/admin/members/{id}/handover`: elenco di ciò che resta alla persona.
- `POST /api/v1/admin/members/{id}/handover`: passa a un'altra persona i tipi di voce scelti (`role`, `control`, `approval`, `body`, `team`, `space`, `unit`, `assignment`, `config`, `delegation`, `work`, `condition`, `finding`, `test`, `audit_request`). Una voce che la persona nuova non può ricevere torna in `left` con il motivo.

Lavori periodici e agganci agli eventi: nessuno.

## Permessi

- Entrambe le rotte richiedono `tenant.admin` con sessione di browser (`shared.AdminSession`): un token API non basta.
- I ruoli sugli elementi si elencano ma non si spostano in blocco (`KindRole` è escluso dall'applicazione): resta una scelta per elemento.
- Azione nel registro: `member.handover`.
- `tenant.admin` ha `*` e passa ogni controllo: qui è anzi il solo ad avere accesso, e agisce con traccia nel registro ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

Nessuna.

## Prove

- Unitarie: `go test ./internal/modules/handover/... ./internal/api/handover/...`
- D'integrazione: `go test -tags devtools -run '^(TestHandoverMovesUnitAssignments|TestScenarioHandoverListsPendingSignatures)$' ./internal/itest`.
- Dal browser: `web/e2e/interface/suspend-person-requirements.spec.ts`

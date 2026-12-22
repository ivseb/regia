# Incarichi sulle unità

L'area assegna e revoca gli incarichi su un'unità organizzativa (ruolo, titolare, ambito, date, motivo), ne mostra l'effetto prima della conferma e gestisce la condivisione di un elemento con altre unità e il suo spostamento di unità. Non contiene la definizione di ruoli, gruppi e membri né le revoche delle campagne di revisione (`internal/platform/admin`, `internal/modules/access`) e nemmeno la struttura delle unità (`internal/modules/reorg`).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/assignments/internal/assignmentssql/*.sql`.

- Incarico → `role_assignments` (ruolo, titolare persona, gruppo o unità, unità di ambito, origine `manual` o `manager`).
- Unità e appartenenze → `org_units` (il sottoalbero si calcola con la funzione `org_subtree`) e `unit_members`.
- Ruoli e titolari → `roles`, `members`, `groups`.
- Condivisione di un elemento con un'unità → `element_shares`, più `elements` per l'unità proprietaria.

## Flussi principali

- **Assegnare un incarico:** `internal/api/assignments/assignments.go` (`assignOnUnit`), `internal/modules/assignments/assignments.go` (`authority`, `validate`, `Assign`), `separation.go` (conflitti), `internal/modules/assignments/internal/assignmentssql/assignments.sql`.
- **Anteprima dell'effetto:** `internal/api/assignments/assignments.go` (`previewAssignment`), `internal/modules/assignments/separation.go` (`Preview`), `impact.go`.
- **Revocare:** `internal/api/assignments/assignments.go` (`revokeAssignment`), `internal/modules/assignments/assignments.go` (`Revoke`), `audit.go`.
- **Condividere un elemento con un'unità:** `internal/api/assignments/assignments.go` (`shareElement`), `internal/modules/assignments/shares.go` (`SetShare`, `RemoveShare`, `SetUnit`).

## Punti d'ingresso

Rotte in `internal/api/assignments/assignments.go`:

- `GET|POST /api/v1/org/units/{id}/assignments`: incarichi dell'unità e nuova assegnazione.
- `POST /api/v1/org/units/{id}/assignments/preview`: anteprima con i conflitti di separazione dei compiti.
- `POST /api/v1/assignments/{id}/revoke`: revoca con motivo.
- `GET /api/v1/members/{id}/assignments`: incarichi di una persona.
- `GET /api/v1/elements/{id}/sharing`, `PUT|DELETE /api/v1/elements/{id}/shares/{unit}`, `PUT /api/v1/elements/{id}/unit`: condivisione e spostamento di un elemento.

Lavori periodici e agganci agli eventi: nessuno.

## Permessi

- Chi amministra assegna ogni ruolo; il responsabile di un'unità assegna solo i ruoli delegabili (`rbac.DelegableRoles`) nel suo sottoalbero (origine `manager`), mai a sé stesso (`authority` in `assignments.go`).
- Vedere gli incarichi richiede `element.read` almeno su un'unità (`canSee` in `list.go`).
- Condividere o spostare un elemento richiede `element.write` sull'unità dell'elemento (`manages`, `SetUnit` in `shares.go`).
- Azioni nel registro: `assignment.create`, `assignment.revoke`, `element.share`, `element.unshare`, `element.unit`.
- `tenant.admin` ha `*` e passa ogni controllo (`engine.ActsAsAdmin`): agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

Nessuna. La scelta dei ruoli che i responsabili possono delegare si imposta nell'organizzazione ([docs/development/delegated-configuration.md](../../../docs/development/delegated-configuration.md)).

## Prove

- Unitarie: `go test ./internal/modules/assignments/...`
- D'integrazione: `go test -tags devtools -run '^(TestAssignmentScopeAndUnitHolder|TestAssignmentPreviewImpact|TestUnitManagerAssignsDelegableRoles|TestUnitAssignmentCoversItsSubtreeOnly|TestElementSharedWithUnit)$' ./internal/itest`
- Dal browser: `web/e2e/access/unit-assignments.spec.ts`

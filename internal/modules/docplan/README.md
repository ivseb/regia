# Piano documentale dei progetti

L'area decide, con righe di configurazione, quali documenti servono a un progetto secondo i suoi dati (dimensione, metodologia…), entro quale fase, chi li scrive e chi li approva. Quando la condizione di una riga diventa vera nasce un deliverable interno con la sua pagina controllata; quando torna falsa e il documento non era approvato, diventa «non più richiesto», mai cancellato. Non contiene le pagine e le loro versioni (`internal/modules/knowledge`) né il progetto e i suoi cancelli (`internal/modules/projects`). Guida: [docs/guide/10-documents.md](../../../docs/guide/10-documents.md); note: [docs/development/projects.md](../../../docs/development/projects.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/docplan/internal/docplansql/*.sql`.

- Righe del piano → `document_plan_rows`; impostazioni → `document_plan_settings`; versioni della configurazione → `document_plan_versions`.
- Deliverable interno → elemento in `elements` con estensione `ext_deliverable`; fasi del piano in `plan_phases`.
- Pagina del documento → `kb_pages` e `page_versions` (scritte tramite `internal/modules/knowledge`), in uno spazio creato da `EnsureSpace` (`spaces`).
- Autori e approvatori → `role_assignments`, `roles`, `groups`, `members`; approvazioni in `approval_requests`, `approval_steps`.
- Letti: `project_requests`, `element_types`, `options`.

## Flussi principali

- **Configurare il piano:** `internal/api/docplan/docplan.go` (`docPlanConfig`, rotta `PUT …/document-plan`), `internal/modules/docplan/config.go` (`Config`, `Save`), `versions.go` (`History`, `Preview`).
- **Far nascere o annullare i deliverable:** `internal/modules/docplan/sync.go` (`Sync`), chiamato quando il progetto nasce o un campo cambia (`docplan.go`: `onFieldsChanged`).
- **Vista del progetto e cancello:** `internal/api/docplan/docplan.go` (`GET /api/v1/projects/{ref}/document-plan`), `internal/modules/docplan/view.go` (`ProjectView`, `Recalc`, `Complete`, `Dossier`).
- **Scrivere un documento e sollecitare:** `internal/modules/docplan/author.go` (`AuthorPage`, `AuthorSave`, `AuthorSend`), `author_change.go` (`ChangeAuthor`), `reminder.go` (`Remind`).

## Punti d'ingresso

Rotte in `internal/api/docplan/docplan.go` (prefisso `/api/v1/projects`):

- `GET|PUT /api/v1/projects/document-plan`, `GET …/document-plan/export`, `GET …/document-plan/history`, `POST …/document-plan/preview`, `POST …/document-plan/import`, `GET …/document-plan/pages/{key}/print`: configurazione del piano.
- `GET /api/v1/projects/{ref}/document-plan`, `POST …/{ref}/document-plan/recalc`, `GET …/{ref}/document-plan/dossier`: piano di un progetto.
- `POST /api/v1/deliverables/{id}/complete`, `POST …/remind`, `PUT …/author`: azioni sul deliverable.
- `GET /api/v1/plan-templates`, `PUT /api/v1/plan-templates/{key}`: modelli del piano.

Lavori periodici: nessuno. Agganci in `Register` (`docplan.go`): `eng.OnFieldsChanged(s.onFieldsChanged)` e `eng.OnTransition(s.onTransition)`, più il fatto del progetto `unapproved_required_documents` e le voci che bloccano un cancello di fase.

## Permessi

- `tenant.admin` per cambiare la configurazione del piano e vederne la cronologia (`config.go`, `versions.go`).
- `projects.plan` (`rbac.ProjectsPlan`) o `tenant.admin` per completare e gestire i deliverable di un progetto (`view.go`); `element.read` per leggere.
- Autori e approvatori di un documento sono indicati dalla riga del piano (ruoli o gruppi), non da un permesso di sistema.
- Azioni nel registro: `docplan.config`, `docplan.recalc`, `docplan.required`, `docplan.complete`, `docplan.remind`, `docplan.author`.
- `tenant.admin` ha `*` e passa ogni controllo: quando supera una regola che a un'altra persona direbbe di no, agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

Nessuna variabile d'ambiente. Il piano è configurazione dell'organizzazione (`document_plan_rows`, `document_plan_settings`), con versioni e anteprima prima del salvataggio.

## Prove

- Unitarie: `go test ./internal/modules/docplan/...`
- D'integrazione: `go test -tags devtools -run '^(TestPianoDocumentale|TestDocumentPlanAuthorGroup|TestAuthorFromPortal|TestDocumentPlanVersions)$' ./internal/itest`
- Dal browser: `web/e2e/projects/docplan.spec.ts`, `web/e2e/projects/projects-documents.spec.ts`

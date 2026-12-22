# Documenti (Knowledge)

L'area gestisce gli spazi di documentazione e le pagine con versioni e diff, blocchi, template, bozze private, commenti a discussione, documenti controllati (revisione, approvazione, promemoria periodici, conferme di lettura), collegamenti agli elementi, ricerca ed esportazione. Non contiene l'accesso per spazio (nel motore, `internal/engine/visibility/space_access.go`), le wiki personali con l'AI (rotte `/api/v1/wiki` in `internal/api/knowledge/wiki.go`, logica in `internal/ai/wiki`) né il piano documentale dei progetti (`internal/modules/docplan`). Note di sviluppo: [docs/development/knowledge.md](../../../docs/development/knowledge.md), [docs/development/knowledge-blocks.md](../../../docs/development/knowledge-blocks.md); guida: [docs/guide/10-documents.md](../../../docs/guide/10-documents.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/knowledge/internal/knowledgesql/*.sql`.

- Spazio → `spaces` (accesso aperto o riservato in `settings`), con i ruoli sullo spazio in `role_assignments`; tipi in `space_types`.
- Pagina → elemento di tipo `page` (`elements`, `element_types`) con `kb_pages`; versioni in `page_versions`; blocco di modifica in `page_locks`.
- Template → `kb_templates`; bozze private → `kb_private_drafts`; elementi citati → `kb_refs`; punti di prova → `kb_proof_points`.
- Discussioni → `kb_threads`, `kb_thread_comments`.
- Letture da confermare → `kb_read_campaigns`, `kb_read_targets`, `kb_read_confirms`, `kb_read_audience`.
- Approvazione e collegamenti: `approval_requests`, `approval_policies`, `process_definitions`, `relations`, `relation_types`, `ext_deliverable`; persone e gruppi: `members`, `groups`, `group_effective_members`, `org_units`.

## Flussi principali

- **Creare e modificare una pagina:** `internal/api/knowledge/knowledge.go`, `internal/modules/knowledge/pages.go`, `page_body.go`, `versions.go`, `locks.go`, `diff.go`.
- **Documento controllato (revisione e approvazione):** `internal/api/knowledge/knowledge.go` (`PUT /api/v1/kb/pages/{ref}/control`), `internal/modules/knowledge/controlled.go`, `knowledge.go` (`afterTransition`), `signature.go`.
- **Conferme di lettura:** `internal/api/knowledge/knowledge_plus.go`, `internal/modules/knowledge/readings.go`, `audience_queries.go`.
- **Bozze private e discussioni:** `internal/api/knowledge/knowledge_plus.go`, `internal/modules/knowledge/drafts.go`, `threads.go`.
- **Ricerca, import ed esportazione:** `internal/modules/knowledge/search.go`, `import.go`, `export.go`.

## Punti d'ingresso

Rotte in `internal/api/knowledge/` (prefisso `/api/v1/kb`):

- `spaces`: elenco, creazione, `{key}` (lettura, modifica), `{key}/access`, `{key}/search`, `{key}/templates`, `{key}/pages`, `{key}/export`, `{key}/import`; `archived-spaces`, `home`, `common-templates`, `templates/{id}`.
- `pages/{ref}`: lettura, `PUT`, `DELETE`, `move`, `versions` (con `{n}` e `restore`), `diff`, `lock`, `control`, `reviewed`, `links`, `threads`, `readings` (con `preview`); `elements/{ref}/documents`, `refs`.
- `drafts` (bozze private, con `publish`), `threads/{id}` (commenti, `resolve`, `reopen`), `audience`, `readings/{id}` (`confirm`, `remind`, `export`).
- `wiki.go` (prefisso `/api/v1/wiki`): pagine della wiki personale (storia, condivisione, esportazione, promozione), con logica in `internal/ai/wiki`.

Lavoro periodico: `Service.RunReminders` (`controlled.go`), avviato da `cmd/regia/serve.go` con `intervals.Knowledge`: promemoria delle revisioni periodiche dei documenti controllati, 14 giorni prima della scadenza. Agganci in `Register` (`knowledge.go`): `eng.OnTransition(s.afterTransition)` per gli esiti di revisione e approvazione, preparatori dei passi e destinazioni dei ruoli (`approval.RegisterPreparers`, `approval.RegisterRoleHomes`).

## Permessi

- Lettura e scrittura seguono l'accesso allo spazio e i permessi sugli elementi: `element.read` per leggere, `element.write` per scrivere pagine e template; l'amministrazione dello spazio spetta a chi lo gestisce o a `tenant.admin`.
- Ruoli sulla pagina controllata: `doc_reviewer` (revisore) e `doc_approver` (approvatore), usati dalla politica di approvazione della fase «In revisione».
- Azioni nel registro, per esempio `kb.space.create`, `kb.space.grant`, `page.control`, `page.review`, `page.approve`, `page.move`, `page.reading.create`, `space.import`, `space.export`.
- `tenant.admin` ha `*` e passa ogni controllo: quando supera una regola che a un'altra persona direbbe di no, agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Il lavoro dei promemoria è misurato con `telemetry.Job(ctx, "knowledge_reminders")`: serie `regia_job_*` con etichetta `worker="knowledge_reminders"`. Per il resto valgono le metriche HTTP e del database di `docs/observability.md`.

## Configurazione

- `REGIA_KNOWLEDGE_INTERVAL` (predefinito 1 ora): intervallo dei promemoria; zero lo disattiva. `REGIA_WORKERS=off` ferma tutti i lavori.
- Impostazioni dello spazio (accesso aperto o riservato) e del documento controllato (frequenza di revisione) si scelgono nell'interfaccia.

## Prove

- Unitarie: `go test ./internal/modules/knowledge/...`
- D'integrazione: `go test -tags devtools -run '^(TestKnowledge|TestKnowledgePlus)$' ./internal/itest`
- Dal browser: `web/e2e/knowledge/` (per esempio `document-editor.spec.ts`, `documents-search.spec.ts`, `restore-version.spec.ts`).

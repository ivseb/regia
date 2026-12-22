# Importazione di progetti

L'area porta in Regia i progetti che un'azienda ha in Jira, in YouTrack o in un foglio di calcolo, con una procedura guidata: caricamento o connessione, analisi, mappatura salvabile come profilo, anteprima senza salvare, esecuzione in background a lotti, report e annullamento. Gli elementi importati sono elementi del motore (epic, story, task, bug e sprint) scritti in blocco, con la chiave d'origine, così un secondo import aggiorna invece di duplicare. Non contiene l'import dei costi e delle ore (`internal/modules/finance`) né l'import delle applicazioni (`internal/modules/architecture`). Guida: [docs/import.md](../../../docs/import.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/importer/internal/importsql/*.sql`.

- Esecuzioni → `import_runs` (con `target` `work_items`; la tabella è condivisa con l'import dei costi), profili di mappatura → `import_profiles`, dati caricati → `import_datasets`.
- Corrispondenza con l'origine → `import_origins` (chiave d'origine ↔ elemento) e `import_created` (che cosa ha creato ogni esecuzione, per l'annullamento).
- Scritti: `elements`, `element_values`, `relations`, `comments`, `attachments`, `activities`, `work_logs`, `ext_sprint`, `spaces`, `field_defs`, `type_fields`, `options`, `option_sets`, `org_units`, `members`.
- Letti: `element_types`, `space_types`, `relation_types`, `ext_application`.

## Flussi principali

- **Caricare o collegare l'origine:** `internal/api/importer/imports.go` (`uploadImport`, `connectImport`), `internal/modules/importer/analyze.go`, `csvsource.go`, `jira.go`, `youtrack.go`, `connect.go`.
- **Mappare e vedere l'anteprima:** `internal/api/importer/imports.go` (`saveImportMapping`, `suggestImportMapping`, `previewImportRun`), `internal/modules/importer/mapping.go`, `suggest.go`, `plan.go`.
- **Eseguire in background:** `internal/api/importer/imports.go` (`startImportRun`), `internal/modules/importer/execute.go`, `runner.go`, `write_issues.go`.
- **Annullare un'importazione:** `internal/api/importer/imports.go` (`rollbackImportRun`), `internal/modules/importer/rollback.go`.

## Punti d'ingresso

Rotte in `internal/api/importer/imports.go`, tutte per `tenant.admin`:

- `GET /api/v1/imports`, `GET /api/v1/imports/catalog`, `POST /api/v1/imports/upload`, `POST /api/v1/imports/connect`: elenco, catalogo di ciò che esiste già, caricamento di un file, collegamento a Jira o YouTrack.
- `GET /api/v1/imports/{id}`, `PUT …/mapping`, `GET …/suggest`, `POST …/profile/{pid}`, `POST …/preview`, `POST …/start`, `POST …/rollback`.
- `GET|POST /api/v1/import-profiles`, `PUT|DELETE /api/v1/import-profiles/{pid}`: profili di mappatura.

Nessun lavoro periodico. L'esecuzione in background gira nel processo del server: allo spegnimento `Service.Close` (agganciato a `srv.RegisterOnShutdown(apiSrv.CloseImports)` in `cmd/regia/serve.go`) ferma i lotti, le esecuzioni restano «interrotte» e si riprendono. Agganci agli eventi del nucleo: nessuno.

## Permessi

- Tutte le rotte richiedono `tenant.admin` (`shared.Can(rbac.TenantAdmin, …)`; l'import crea spazi, campi e membri). Azioni nel registro: `import.upload`, `import.start`, `import.done`, `import.rollback`, `import.profile`.
- `tenant.admin` ha `*` e passa ogni controllo: qui è anzi il solo ad avere accesso ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

- `REGIA_IMPORT_ALLOW_PRIVATE`: consente le importazioni da Jira o YouTrack su reti interne (implicito in sviluppo).
- `REGIA_MAX_UPLOAD_MB` (predefinito 25) limita gli allegati importati; il caricamento di un file di importazione ha il proprio tetto di 512 MiB (`maxImportUpload`).

## Prove

- Unitarie: `go test ./internal/modules/importer/...`
- D'integrazione: `go test -tags devtools -run '^(TestImportJiraCSV|TestImportYouTrackCSVAndRollback|TestImportGenericCSV|TestImportJiraAPI|TestImportYouTrackAPI)$' ./internal/itest`
- Dal browser: nessuna prova dedicata.

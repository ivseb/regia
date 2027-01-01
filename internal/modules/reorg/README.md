# Riorganizzazioni

Il modulo `reorg` prepara le riorganizzazioni dell'albero (unità spostate sotto un altro padre o chiuse) come bozze con data di efficacia. Prima di programmarle mostra chi guadagna e chi perde accesso; poi un lavoro periodico le applica tutte insieme nel giorno indicato. Risponde anche a «chi poteva vedere questo oggetto in quella data», dalla storia di incarichi, appartenenze e albero. Non contiene l'organigramma corrente e gli incarichi (stanno in `internal/api/organization`) né le approvazioni, che il modulo lascia come sono: il passo aperto ricorda il livello che doveva firmare.

## Entità e tabelle

- Riorganizzazione (`org_reorgs`): titolo, nota, data di efficacia, stato (bozza, programmata, applicata, annullata). Letta e scritta.
- Spostamenti (`org_reorg_moves`): ogni unità con il nuovo padre o la chiusura. Letti e scritti.
- Unità (`org_units`): lette per l'anteprima; scritte all'applicazione (nuovo padre, archiviazione).
- Storia dell'albero e degli oggetti (funzioni `unit_chain_at`, `org_units_at`, `unit_readers_at`; tabella `element_unit_history`): lette per «chi poteva vedere».
- Incarichi e gruppi (`role_assignments`, `roles`, `group_effective_members`, `members`): letti per calcolare chi guadagna o perde accesso.
- Elementi e condivisioni (`elements`, `element_shares`): letti nell'anteprima e nella storia.
- Approvazioni (`approval_requests`, `approval_steps`): lette per l'effetto sulle firme.

Le query sono in `internal/reorgsql` (`reorg.sql`, `preview.sql`, `history.sql`).

## Flussi principali

- **Preparare e programmare:** `internal/api/reorg/reorg.go` (`createReorg`, `updateReorg`, `scheduleReorg`) → `reorg.go` (`Save`, `Schedule`, `Cancel`) → `internal/reorgsql/reorg.sql`.
- **Anteprima degli accessi:** `internal/api/reorg/reorg.go` (`previewReorg`) → `preview.go` (`Preview`) → `internal/reorgsql/preview.sql`.
- **Applicare alla data:** `cmd/regia/serve.go` → `due.go` (`RunDue`, `ApplyDue`) → `internal/reorgsql/reorg.sql`.
- **Chi poteva vedere un oggetto:** `internal/api/reorg/reorg.go` (`elementViewersAt`) → `history.go` (`WhoCouldSee`) → `internal/reorgsql/history.sql`.

## Punti d'ingresso

Rotte in `internal/api/reorg/reorg.go`:

- `GET|POST /api/v1/org/reorgs`: elenco e creazione di una bozza.
- `PUT /api/v1/org/reorgs/{id}`: modifica la bozza.
- `GET /api/v1/org/reorgs/{id}/preview`: chi guadagna e chi perde accesso.
- `POST /api/v1/org/reorgs/{id}/schedule`, `POST /api/v1/org/reorgs/{id}/cancel`: programma o annulla.
- `GET /api/v1/elements/{id}/viewers-at`: chi vedeva l'oggetto in un giorno (`at`).

Lavoro periodico: `reorg.RunDue` (`due.go`), avviato da `cmd/regia/serve.go` ogni `REGIA_REORG_INTERVAL` (15 minuti di serie); applica le riorganizzazioni programmate giunte alla data di efficacia in tutte le organizzazioni. Una che non si applica più (per esempio per un ciclo creato nel frattempo) non ferma le altre: resta programmata con il motivo (`failed_at`, `failure_code`, `failure_detail`), si riprova a ogni giro e chi l'ha programmata riceve un avviso solo.

## Permessi

- Creare, modificare, programmare, annullare e vedere l'anteprima: `tenant.admin` (`requireAdmin` in `reorg.go`).
- «Chi poteva vedere»: `tenant.admin` oppure `access.review`.
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)). Le azioni registrate sono `org.reorg.create`, `org.reorg.update`, `org.reorg.schedule`, `org.reorg.cancel`, `org.reorg.apply` e `org.reorg.fail`.

## Metriche

Il giro periodico passa da `telemetry.Job(ctx, "reorg")`: espone `regia_job_runs_total`, `regia_job_errors_total`, `regia_job_items_total` (riorganizzazioni applicate) e `regia_job_duration_seconds` con l'etichetta del lavoro `reorg`. Per il resto valgono le metriche HTTP e del database di [docs/observability.md](../../../docs/observability.md).

## Configurazione

- `REGIA_REORG_INTERVAL`: frequenza del giro (di serie `15m`; zero lo disattiva). Definita in `internal/platform/config/workers.go`; con `REGIA_WORKERS=off` nessun lavoro parte.

## Prove

- Unitarie: `go test ./internal/modules/reorg/...`
- Integrazione: `go test -tags devtools -run '^(TestReorgDraftPreviewApply|TestWhoCouldSeeAtDate)$' ./internal/itest`
- Browser: nessuna cartella dedicata in `web/e2e/`.

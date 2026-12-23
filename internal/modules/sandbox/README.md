# Ambiente di prova

Il modulo `sandbox` gestisce l'ambiente di prova: la copia della configurazione tra l'organizzazione principale e la sua prova, il confronto per oggetto e la promozione di ciò che è stato cambiato nella prova verso il principale. La prova è un'organizzazione vera (`<slug>-prova`), creata sullo stesso account dell'amministratore: niente secondo database. Non contiene la creazione di organizzazioni (`internal/platform/tenant`) né gli oggetti promossi, che restano di campi, tipi, processi, cancelli, organi di governo e cataloghi dei requisiti. Guida: [docs/development/sandbox.md](../../../docs/development/sandbox.md).

## Entità e tabelle

- Collegamento (`sandbox_links`): una riga in ciascuna organizzazione, con l'impronta di partenza (baseline) di ogni oggetto. Letto e scritto.
- Storico delle promozioni (`sandbox_promotions`): scritto a ogni promozione, letto per l'elenco.
- Oggetti confrontati e promossi: campi e opzioni (`field_defs`, `options`), tipi (`element_types`, `type_fields`, `type_lock_settings`, `type_data_locks`, `type_lock_corrections`), processi (`process_definitions`, `process_versions`), cancelli (`gate_policies`), organi di governo (`governance_bodies`), cataloghi dei requisiti (`requirement_catalogs`). Letti da entrambi i lati e scritti nel principale.
- Copia iniziale: gruppi, spazi, ruoli, scorecard (`scorecards`) e un campione di elementi (`elements`, `element_ref_counters`); letti dal principale, scritti nella prova.
- Lingua e valuta (`tenant_language`, `tenants`): letti.

Le query sono in `internal/sandboxsql` (`copy.sql`, `link.sql` e altri file). La migrazione 0065 introduce il confronto.

## Flussi principali

- **Creare o ricreare la prova:** `internal/api/sandbox/routes.go` → `internal/api/sandbox/sandbox.go` (`sandboxCreate`, `sandboxRecreate`) → `copy.go` (`CopyConfig`, `ClearConfig`) → `scorecards.go` (`preserveScorecards`).
- **Confrontare:** `internal/api/sandbox/sandbox.go` (`sandboxDiff`) → `snapshot.go` (`Snapshot`) → `diff.go` (`ComputeDiff`).
- **Promuovere:** `internal/api/sandbox/sandbox.go` (`sandboxPromote`) → `promote.go` (`Promoter.Apply`) → `promote_data.go` → `link.go` (`InsertPromotion`, `RefreshBaseline`).
- **Storico:** `internal/api/sandbox/sandbox.go` (`sandboxHistory`) → `link.go` (`PromotionHistory`).

## Punti d'ingresso

Rotte in `internal/api/sandbox/sandbox.go` (registrate da `routes.go`):

- `GET /api/v1/sandbox`: stato dell'ambiente (principale o prova, collegamento).
- `POST /api/v1/sandbox`: crea la prova (con o senza campione di elementi).
- `POST /api/v1/sandbox/recreate`: svuota la prova e la ricopia dal principale.
- `GET /api/v1/sandbox/diff`: oggetti cambiati, con i conflitti.
- `POST /api/v1/sandbox/promote`: promuove gli oggetti scelti, in una sola transazione.
- `GET /api/v1/sandbox/promotions`: storico.

Nessun lavoro periodico né aggancio agli eventi del nucleo.

## Permessi

- `GET /api/v1/sandbox`: qualsiasi persona dell'organizzazione.
- Tutte le altre rotte: `tenant.admin`.
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)). Azioni registrate: `sandbox.create`, `sandbox.recreate`, `sandbox.promote`.

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna.

## Prove

- Unitarie: `go test ./internal/modules/sandbox/...`
- Integrazione: `go test -tags devtools -run '^(TestSandboxEnvironmentPromote|TestSandboxRecreatePreservesPublishedScorecard|TestDataBlocksSandbox|TestDefaultBlocksSandbox)$' ./internal/itest`
- Browser: `web/e2e/governance/sandbox-promotion.spec.ts`.

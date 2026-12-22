# Revisione degli accessi

L'area gestisce le campagne in cui chi è responsabile conferma o revoca ruoli, gruppi ed esterni di Regia o i conti delle applicazioni del catalogo, le scadenze degli accessi e le evidenze per la conformità. Non contiene la modifica diretta di ruoli, gruppi e membri (sta in `internal/platform/admin`, che applica anche le revoche) né il catalogo delle applicazioni (`internal/modules/architecture`). Guida per chi la usa: [docs/access-review.md](../../../docs/access-review.md); note di sviluppo: [docs/development/access-review.md](../../../docs/development/access-review.md).

## Entità e tabelle

Lo schema sta in `migrations/0000_baseline.sql`; le query in `internal/modules/access/internal/accesssql/*.sql`.

- Campagna → `access_campaigns` (tipo `regia` o `applications`, stato bozza/aperta/chiusa, perimetro e revisori in jsonb).
- Voce di campagna → `access_review_items`: fotografia al lancio di un ruolo, un gruppo o un ruolo applicativo, con decisione ed esito.
- Conto di applicazione → `app_accounts`, con lo storico in `app_account_imports` e `app_account_events`.
- Accessi di Regia che la campagna legge e può revocare: `members`, `role_assignments`, `roles`, `groups`, `group_members`, `idp_group_mappings`.
- Contesto: `org_units`, `elements` e `element_types` (applicazioni del catalogo), `spaces`, `tenants`.
- Scadenze: colonne di scadenza su `members`, `role_assignments`, `group_members`.

## Flussi principali

- **Lancio di una campagna:** `internal/api/access/access.go` (`accCreate`, `accLaunch`), `internal/modules/access/access.go` (`Create`), `launch.go` (fotografia delle voci), `internal/modules/access/internal/accesssql/campaigns.sql`.
- **Decisione dei revisori e revoca:** `internal/api/access/access.go` (`accDecide`), `internal/modules/access/items.go` (`Decide`, `Apply`, `Resolve`, `Reassign`), poi `internal/platform/admin/review.go` per la revoca vera.
- **Chiusura e evidenza:** `internal/api/access/access.go` (`accClose`), `internal/modules/access/close.go` (`Close`, `ExportCSV`), `internal/modules/grc/` (collettore `iam.access_review`).
- **Conti delle applicazioni:** `internal/api/access/access.go` (`accImport`), `internal/modules/access/accounts.go` (`ImportAccounts`), `accounts_import.go`, `internal/modules/access/internal/accesssql/app_accounts_write.sql`.

## Punti d'ingresso

Rotte in `internal/api/access/access.go`:

- `PUT /api/v1/admin/members/{id}/expiry`, `PUT /api/v1/admin/role-assignments/{id}/expiry`, `PUT /api/v1/admin/groups/{id}/members/{member}/expiry`: imposta la scadenza di accesso, ruolo o appartenenza. `GET /api/v1/admin/expiring`: elenco delle scadenze vicine.
- `GET|POST /api/v1/access-reviews`, `GET /api/v1/access-reviews/mine`: elenco, creazione, voci assegnate a chi legge.
- `GET|PATCH|DELETE /api/v1/access-reviews/{ref}`: dettaglio, modifica, cancellazione.
- `POST /api/v1/access-reviews/{ref}/launch`, `…/close`, `…/decide`, `…/reassign`, `…/apply`, `…/resolve`; `GET …/items`, `GET …/export.csv`.
- `GET /api/v1/access/applications`, `GET|POST /api/v1/access/applications/{app}/accounts`, `GET …/history`: conti importati e storico.

Lavoro periodico: `Service.Run` in `periodic.go`, avviato da `cmd/regia/serve.go` (`jobs.withLog(intervals.Access, …)`, lavoro `access`). Per ogni organizzazione toglie ruoli e appartenenze scaduti, avvisa sette giorni prima, chiude le segnalazioni «da fare nell'IdP» quando l'IdP ha tolto la persona, manda i promemoria ai revisori e revoca gli incarichi manuali non confermati di chi ha cambiato unità. Non ci sono agganci agli eventi del nucleo.

## Permessi

- `access.review` (`rbac.AccessReview`): lanciare e chiudere campagne, importare conti, applicare le revoche che i revisori non possono fare. Di serie ce l'ha il ruolo «Responsabile degli accessi» (`access_manager`).
- `access.import` (`rbac.AccessImport`): inviare i conti di un'applicazione dall'API; pensato per i token di pipeline.
- `audit.read` e `grc.read`/`grc.admin` permettono di vedere campagne e storico per l'audit.
- I revisori indicati nella campagna decidono sulle loro voci senza permesso dedicato; nessuno rivede i propri accessi.
- `tenant.admin` ha `*` e passa ogni controllo: quando supera una regola che a un'altra persona direbbe di no, agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Il lavoro periodico è misurato con `telemetry.Run(ctx, "access", …)`: compaiono `regia_job_runs_total`, `regia_job_errors_total`, `regia_job_items_total` e `regia_job_duration_seconds` con etichetta `worker="access"`. Per il resto valgono le metriche HTTP e del database di [docs/observability.md](../../../docs/observability.md).

## Configurazione

- `REGIA_ACCESS_INTERVAL` (predefinito 15 minuti): intervallo del giro periodico; zero lo disattiva.
- `REGIA_WORKERS=off` ferma tutti i lavori periodici della replica.
- Il resto (parti, filtri, revisori, esito dei non decisi) si sceglie nella singola campagna.

## Prove

- Unitarie: `go test ./internal/modules/access/...`
- D'integrazione: `go test -tags devtools -run '^(TestAccessDeadlines|TestAccessReviewRegia|TestAccessReviewApplications|TestAccessReviewByUnitManager)$' ./internal/itest`
- Dal browser: `web/e2e/access/access-review.spec.ts`

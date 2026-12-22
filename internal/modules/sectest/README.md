# Test di sicurezza

Il modulo `sectest` gestisce il test di sicurezza pianificato (pentest, DAST, revisione del codice, audit): un elemento `security_test` con chiave `PT-n` e un suo ciclo di vita (richiesta, lista di controllo della preparazione, finestra e fornitore, esecuzione, esito), i rilievi che diventano vulnerabilità come le altre, la verifica in blocco dei requisiti coperti dall'esito e la ripetizione periodica secondo la criticità dell'applicazione. Non contiene le vulnerabilità (`devsecops`), i requisiti (`requirements`) né la parte svolta dal fornitore, che sta nelle rotte `internal/api/suppliers/supplier_security.go`. Guide: [docs/security-testing.md](../../../docs/security-testing.md) e [docs/development/security-tests.md](../../../docs/development/security-tests.md).

## Entità e tabelle

- Test di sicurezza (`elements` con `ext_security_test`): letto e scritto; applicazioni coperte e fornitore.
- Lista di controllo di preparazione (`security_test_checklist`): letta e scritta.
- Cadenza per criticità (`sectest_cadence`), impostazioni (`sectest_settings`) e avvisi già inviati (`sectest_notices`): letti e scritti.
- Rilievi (`findings`): scritti come vulnerabilità del modulo `devsecops`; verifiche dei requisiti (`requirement_verifications`): scritte con la verifica in blocco.
- Applicazioni (`ext_application`), spazi (`spaces`, `space_types`), processo (`process_definitions`), ruoli (`roles`, `role_assignments`), persone (`members`, `org_units`): letti.

Le query sono in `internal/sectestsql`. Il modello di partenza (tipo, processo, lista) è `starter/security_test_standard.json`.

## Flussi principali

- **Creare e far avanzare un test:** `internal/api/sectest/routes.go` → `internal/api/sectest/sectest.go` (`secCreate`, transizioni) → `tests.go` (`Create`, `Update`) → `sectest.go` (`actionStage`, controlli di fase) → `internal/sectestsql`.
- **Lista di controllo:** `internal/api/sectest/sectest.go` → `checklist.go` (`AddChecklistItem`, `UpdateChecklistItem`) → `internal/sectestsql/checklist.sql`.
- **Rilievi e verifica dei requisiti:** `internal/api/sectest/sectest.go` (`secAddFindings`, `secVerify`, `requirementsBulk`) → `findings.go`, `internal/modules/requirements/verify_sectest.go`.
- **Cadenza e scadenze:** `cmd/regia/serve.go` → `cadence.go` (`RunCadence`, `CheckCadence`, `Due`, `Book`) → `deadlines.go` (fonte per le scadenze del nucleo) → `misura.go` (conteggi per gli indicatori).

## Punti d'ingresso

Rotte in `internal/api/sectest/sectest.go` (registrate da `routes.go`), sotto `/api/v1/security-tests`:

- `GET|POST /`: elenco e creazione; `GET /due`; `POST /book` (prenota il test dovuto); `GET|PUT /config`; `POST /setup`.
- `GET|PUT|PATCH /{ref}`; `POST /{ref}/transitions`.
- `GET|POST /{ref}/checklist`, `PUT|DELETE /{ref}/checklist/{n}`.
- `GET|POST /{ref}/findings`; `POST /{ref}/verify`.
- `POST /api/v1/elements/{ref}/requirements/bulk`: azioni in blocco sui requisiti.

Il lavoro del fornitore sui test (`/api/v1/security-tests/{ref}/supplier-work`, `/api/v1/supplier-portal/security-work`) è in `internal/api/suppliers/supplier_security.go`.

Aggancio al nucleo (`sectest.go`, `Register`): fatti sui tipi test, applicazione e progetto; controlli `CheckChecklist` e `CheckOutcome` per i cancelli di fase; azione di stadio; fonte di scadenze «Test di sicurezza in scadenza». Lavoro periodico: `RunCadence`, ogni `REGIA_SECURITY_CADENCE_INTERVAL` (24 ore): avvisa una volta sola dei test in scadenza o scaduti.

## Permessi

- `element.read`: legge i test.
- Creare e curare un test (`canManage`): `devsecops.vuln` (sicurezza), `tenant.admin` o `element.write`.
- Registrare rilievi e fare la verifica (`canSecure`): `devsecops.vuln` o `tenant.admin`; verifica anche il titolare del test concluso.
- Configurare la cadenza e la lista di partenza (`canConfigure`): `devsecops.admin` o `tenant.admin`.
- Permessi definiti in `internal/platform/rbac/devsecops.go`.
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

`RunCadence` usa `telemetry.Job`: `regia_job_runs_total`, `regia_job_errors_total`, `regia_job_items_total` (avvisi inviati) e `regia_job_duration_seconds` con l'etichetta del lavoro `security_cadence`. Per il resto valgono le metriche HTTP e del database di [docs/observability.md](../../../docs/observability.md).

## Configurazione

- `REGIA_SECURITY_CADENCE_INTERVAL`: frequenza del controllo (di serie `24h`; zero lo disattiva), in `internal/platform/config/workers.go`; con `REGIA_WORKERS=off` nessun lavoro parte.
- Impostazioni dell'organizzazione (`sectest_cadence`, `sectest_settings`): cadenza per livello di criticità e preavviso, da `PUT /api/v1/security-tests/config`.

## Prove

- Unitarie: `go test ./internal/modules/sectest/... ./internal/api/sectest/...`
- Integrazione: `go test -tags devtools -run '^TestSecurityTest$' ./internal/itest`
- Browser: `web/e2e/delivery/test-security.spec.ts`.

# Avvio guidato

Il pacchetto `internal/modules/setup` contiene le letture e le scritture del database per «Inizia da qui»: i conti che dicono quali passi della messa in servizio sono fatti, i modelli applicati e i processi ripristinabili, le deleghe dei passi, la prova finale. La logica dei passi, i modelli per tipo di azienda e le rotte stanno in `internal/api/setup`. Non contiene la creazione di un'organizzazione (`internal/platform/tenant`) né il contenuto dei modelli, che vive nei moduli (per esempio [`regulated`](../regulated/README.md)). Guide: [docs/first-setup.md](../../../docs/first-setup.md) e [docs/development/first-setup.md](../../../docs/development/first-setup.md).

## Entità e tabelle

- Stato della pagina (`setup_state`) e passi confermati (`setup_reviewed_steps`): letti e scritti.
- Modelli applicati (`setup_applied_models`): letti e scritti a ogni applicazione, ripristino di un processo e verifica di un catalogo.
- Deleghe dei passi (`setup_assignments`): lette e scritte.
- Conti per lo stato dei passi (sola lettura): `members`, `invitations`, `org_units`, `unit_members`, `spaces`, `space_types`, `element_types`, `type_fields`, `field_defs`, `process_definitions`, `process_versions`, `approval_policies`, `review_types`, `governance_bodies`, `governance_body_members`, `frameworks`, `framework_versions`, `integrations`, `config_assignments`, `tenant_modules`, `fiscal_years`, `elements`, `discovery_config`, `discovery_creators`.

Le query sono in `internal/setupsql` (`counts.sql`, `applied.sql`, `models.sql`, `guide.sql`, `person.sql`, `trial.sql`).

## Flussi principali

- **Stato dei passi:** `internal/api/setup/routes.go` → `internal/api/setup/setup.go` (`setupSteps`) → `counts_queries.go` → `internal/setupsql/counts.sql`.
- **Applicare un modello:** `internal/api/setup/setup.go` (`setupPreview`, `setupApply`) → `internal/api/setup/setup_models.go` (`runModelAs`, `ApplyModelFull`) → `models_queries.go` → `applied_queries.go`.
- **Ripristinare un processo o verificare un catalogo:** `internal/api/setup/setup_applied.go` → `applied_queries.go` → `internal/setupsql/applied.sql`.
- **Scelta di partenza:** `internal/api/setup/setup_start.go` (`startModels`, `runStart`) → gli stessi modelli.
- **Deleghe e prova:** `internal/api/setup/setup_assignments.go`, `setup_trial.go`, `setup_person.go` → `guide_queries.go`, `person_queries.go`, `trial_queries.go`.
- **Primo accesso a un'istanza vuota:** `internal/api/setup/first_access.go` (`initialSetup`) → `internal/platform/tenant`.

## Punti d'ingresso

Rotte registrate da `internal/api/setup/routes.go` (`setup.go` e file collegati):

- `GET /api/v1/setup`: passi con stato calcolato; `POST|DELETE /api/v1/setup/close`; `POST|DELETE /api/v1/setup/steps/{key}/reviewed`.
- `GET /api/v1/setup/models`, `GET|POST /api/v1/setup/models/{key}`: elenco, anteprima e applicazione dei modelli.
- `GET /api/v1/setup/applied`; `GET /api/v1/setup/applied/processes/{key}` e `POST .../restore`; `POST /api/v1/setup/applied/catalogs/{key}/verify`.
- `GET|POST /api/v1/setup/assignments`: deleghe dei passi (qualunque utente interno, entro la delega).
- `GET|POST /api/v1/setup/start`: anteprima e applicazione della scelta di partenza (`setup_start.go`).
- `POST /api/v1/setup/test-run`: prova con una richiesta finta; `GET /api/v1/setup/path`.
- `POST /api/v1/auth/setup`: creazione guidata della prima organizzazione, con il codice di `keys/setup.code`.

Da riga di comando: `regia tenant apply-model --slug <organizzazione> --model <chiave>` (`cmd/regia/tenant.go`). Nessun lavoro periodico né aggancio agli eventi del nucleo.

## Permessi

- `tenant.admin`: tutte le rotte di setup, salvo `assignments` (un utente interno agisce entro la delega ricevuta) e `auth/setup` (protetta dal codice monouso).
- Lo stato di avanzamento non concede permessi e non pubblica configurazioni.
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)). Azioni registrate: `setup.model.apply`, `setup.process.restore`, `setup.catalog.verify`, `setup.step.review`, `setup.start.apply`, `setup.step.assignment`, `setup.step.trial`.

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna variabile d'ambiente propria. Il codice di primo accesso è un file nella cartella dati (`keys/setup.code`), monouso e valido un'ora.

## Prove

- Unitarie: `go test ./internal/modules/setup/... ./internal/api/setup/...`
- Integrazione: `go test -tags devtools -run '^(TestSetupModelAndRestore|TestSetupModelFromRecordedCommandLine|TestSetupStart.*)$' ./internal/itest`
- Browser: `web/e2e/setup/first-setup.spec.ts`, `web/e2e/setup/bootstrap.spec.ts`, `web/e2e/setup/admin-setup-guide.spec.ts`.

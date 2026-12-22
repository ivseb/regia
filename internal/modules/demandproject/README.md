# Dal demand al progetto (modello di avvio)

Il pacchetto porta in un'organizzazione il modello di avvio «Dal demand al progetto»: la richiesta diventa candidata, si mette a punto, passa dalla verifica del budget ed entra in portafoglio; da lì nasce il progetto, che si avvia solo se il costo pianificato sta nel budget approvato. È tutta configurazione, applicata con la funzione `Apply`. Non ha rotte né tabelle proprie e non contiene le regole di nascita del progetto dalla richiesta e dello sblocco del budget a tranche (`internal/modules/projects`), né il congelamento della richiesta in portafoglio (`internal/modules/demand`). Note di sviluppo: [docs/development/demand-to-project.md](../../../docs/development/demand-to-project.md).

## Entità e tabelle

Il pacchetto non crea tabelle: scrive configurazione in quelle esistenti (schema in `migrations/0000_baseline.sql`; query in `internal/modules/demandproject/internal/demandprojectsql/model.sql`).

- Ruoli del modello (`project_pmo`, `area_pm`) → `roles` e `project_roles`.
- Campi «cosa si chiede» e «Dimensione del progetto» → `field_defs`, `type_fields`, `element_types`.
- Politica di approvazione dello stage-gate → `approval_policies`, con `governance_bodies` per gli organi proponenti.
- Modello di pagina del documento dei requisiti di business → `kb_templates`; riga del piano documentale tramite `internal/modules/docplan`.
- Verifiche tecniche tolte dal processo → `review_types`.
- Impostazioni → `project_settings` e quelle del demand (congelamento in portafoglio, budget a tranche).
- Processi `demand_standard` e `project_standard`: nuove versioni pubblicate dal motore (`internal/engine`), senza toccare le richieste e i progetti già avviati.

## Flussi principali

- **Applicare il modello:** `internal/api/setup/setup_models.go` (`setupApply`, `runModelAs`, `demandProjectDeps`), `internal/modules/demandproject/demandproject.go` (`Apply`).
- **Trasformare i processi:** `internal/modules/demandproject/demandproject.go` (`RequestDefinition`, `ProjectDefinition`, `publishNew`).
- **Impostazioni:** `internal/modules/demandproject/demandproject.go` (`applyFreeze`), `tranche.go` (`applyTranches`), che chiamano `demand.EnsureFreeze` e `projects.EnsureTranches`.
- **Documento dei requisiti di business:** `internal/modules/demandproject/demandproject.go` (`brTemplate`, `applyDocumentPlan`), `internal/modules/docplan/`.

## Punti d'ingresso

Il pacchetto non ha rotte. Lo chiama `internal/api/setup/setup_models.go` con la chiave `demand_project` (`ModelKey`), che accende i moduli `demand`, `work` e `knowledge`. Rotte di preparazione in `internal/api/setup/setup.go`, tutte per `tenant.admin`: `GET /api/v1/setup/models`, `GET|POST /api/v1/setup/models/{key}` (anteprima e applicazione), `GET /api/v1/setup/applied`, `GET /api/v1/setup/applied/processes/{key}` e `POST …/restore`.

Lavori periodici e agganci agli eventi: nessuno.

## Permessi

- Applicare un modello richiede `tenant.admin` (`shared.Can(rbac.TenantAdmin, …)` nelle rotte di `setup`).
- I ruoli creati dal modello non danno permessi di sistema: «PMO di progetto» e «PM d'area» valgono sul progetto.
- `tenant.admin` ha `*` e passa ogni controllo; nelle rotte di preparazione è anzi il solo ad avere accesso ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

Nessuna variabile d'ambiente. Ogni passo di `Apply` è idempotente: crea ciò che manca e non tocca ciò che c'è; le due impostazioni (congelamento e tranche) si accendono solo se l'organizzazione non le ha mai scelte.

## Prove

- Unitarie: `go test ./internal/modules/demandproject/...`
- D'integrazione: `go test -tags devtools -run '^(TestDemandProjectModel|TestDemandProjectModelAfterRegulated)$' ./internal/itest`
- Dal browser: nessuna prova dedicata; il percorso è coperto da `web/e2e/projects/` (per esempio `projects-start-gate.spec.ts`).

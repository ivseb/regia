# Change di esercizio

L'area gestisce il change, cioè l'autorizzazione a portare un intervento in produzione: un elemento di tipo `change` con il suo processo, agganciato all'anagrafica dei rilasci del DevSecOps. Contiene la scheda, la finestra e il piano di rollback, le applicazioni toccate, le verifiche dopo il rilascio e il perimetro dell'autorizzazione. Non contiene l'anagrafica `changes`, i rilasci, il calendario dei change e il gate (`internal/modules/devsecops`), né i modelli di change standard (`internal/modules/changemodel`) e le sedute del CAB (`internal/modules/governance`). Note di sviluppo: [docs/development/change.md](../../../docs/development/change.md); guida: [docs/change.md](../../../docs/change.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/change/internal/changemgmtsql/*.sql`.

- Change → elemento in `elements` (tipo `change` in `element_types`, spazio `CHG`) più la riga di anagrafica in `changes`.
- Autorizzazione → `approval_requests`, `approval_policies`, `approval_steps` (politica «Autorizzazione del change»).
- Verifiche dopo il rilascio → `change_verifications`; elenco di partenza in `change_settings`.
- Perimetro dell'autorizzazione → `change_scope_revisions`, con `services`, `environments`, `releases`, `deployments`, `deployments_live`.
- Collegamenti con le applicazioni → `relations` (tipo `change_concerns`) e `ext_application`.
- Letti: `roles`, `role_assignments`, `members`, `groups`, `governance_bodies`, `vuln_policy`, `vuln_exceptions`, `findings`, `check_runs`, `process_definitions`, `field_defs`.

## Flussi principali

- **Registrare un change:** `internal/api/change/change.go` (`chgCreate`), `internal/modules/change/create.go` (`Create`), `registry.go` (creazione dell'elemento e copia dei responsabili delle applicazioni).
- **Autorizzazione:** passaggi di fase in `authorization.go` (`onTransition`), che segna o toglie l'autorizzazione sull'anagrafica; il gate di rilascio la legge in `internal/modules/devsecops`.
- **Change nato da un rilascio pianificato o dalla pipeline:** `registry.go` (`onNoted`, `onInProduction`), `from_plan.go` (`onPlanned`).
- **Piano, applicazioni e verifiche:** `internal/api/change/change.go` (`chgSavePlan`, `chgSaveApplications`, `chgSaveVerifications`), `plan.go`, `management.go`, `checks.go`.
- **Riesame del perimetro:** `internal/api/change/change.go` (`chgReview`), `scope.go` (`Scope`, `Review`).

## Punti d'ingresso

Rotte in `internal/api/change/change.go`:

- `POST /api/v1/changes`: registra un change. `GET /api/v1/changes/{ref}`: scheda.
- `GET|PUT /api/v1/changes/{ref}/verifications`: verifiche dopo il rilascio.
- `PUT /api/v1/changes/{ref}/plan`, `PUT /api/v1/changes/{ref}/applications`: piano e applicazioni toccate.
- `POST /api/v1/changes/{ref}/review`: riesame del perimetro.
- `GET|PUT /api/v1/changes/settings`: elenco di partenza delle verifiche.

Lavori periodici: nessuno. Agganci al nucleo in `Register` (`change.go`): `eng.OnTransition(s.onTransition)` e, sugli eventi del DevSecOps, `devsecops.EventChange`, `devsecops.EventChangeInProduction`, `devsecops.EventChangePlanned`.

## Permessi

- Registrare un change richiede `element.write` o `release.manage` (`rbac.ReleaseManage`, ruolo «Release manager»); leggere le verifiche richiede `element.read`.
- Le impostazioni (`PUT /api/v1/changes/settings`) richiedono `tenant.admin`.
- Ruoli sull'elemento: `change_manager` (assegnato a chi registra), `application_owner`, `operations_owner`; chi è `change_manager` può rifare il riesame del perimetro.
- Azioni nel registro: `devsecops.change.create`, `devsecops.change.verifications`, `devsecops.change.settings`, `devsecops.change.applications`, `devsecops.change.scope_review`.
- `tenant.admin` ha `*` e passa ogni controllo: quando supera una regola che a un'altra persona direbbe di no, agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

Nessuna variabile d'ambiente. L'elenco di partenza delle verifiche è un'impostazione dell'organizzazione (`change_settings`); il processo `change_standard` e i campi si preparano con `provision.go` e `starter/*.json`.

## Prove

- Unitarie: `go test ./internal/modules/change/...`
- D'integrazione: `go test -tags devtools -run '^(TestChangeCycle|TestChangeRollbackAndRevokedAuthorization|TestChangeReleaseCreatesElement|TestChangeBackfill|TestGateChangeAuthorized|TestChangeManageable|TestReleaseManagerCreaIlChange|TestChangeScopeRevision|TestChangeScopeServices|TestChangeWindowAndGate)$' ./internal/itest`
- Dal browser: `web/e2e/delivery/change.spec.ts`, `web/e2e/delivery/change-calendar.spec.ts`

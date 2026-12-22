# Scadenze e classi di deroga

L'area tiene in comune a deroghe ai requisiti, eccezioni sulle vulnerabilità e piani di rimedio le classi di deroga (durata massima, rinnovi ammessi, preavviso) e la coda unica delle scadenze, a cui ogni modulo aggiunge le sue sorgenti. Non contiene le deroghe ai requisiti (`internal/modules/requirements`), le eccezioni e i piani di rimedio (`internal/modules/devsecops`), né le decisioni di ratifica degli organi (`internal/modules/governance`). Note di sviluppo: [docs/development/deadlines.md](../../../docs/development/deadlines.md); guida: [docs/waivers.md](../../../docs/waivers.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/deadlines/internal/deadlinessql/*.sql`.

- Classe di deroga → `waiver_classes` (tipo di richiesta, condizione, giorni massimi, rinnovi, preavviso, ratifica in seduta).
- La coda non ha tabelle: ogni sorgente (`Source`) legge le sue. Le sorgenti proprie leggono `ext_exception` ed `elements` (deroghe ai requisiti), `vuln_exceptions`, `vuln_exception_findings`, `vuln_remediation_steps`, `vuln_policy`, `findings` (eccezioni, piani e tappe), `gate_overrides` (override del gate), con `approval_requests`, `approval_steps`, `governance_bodies`, `requirement_settings`, `org_units`, `members`, `ext_application`.

## Flussi principali

- **Definire le classi:** `internal/api/deadlines/waivers.go` (`createWaiverClass`, `updateWaiverClass`), `internal/modules/deadlines/classes.go` (`CreateClass`, `UpdateClass`).
- **Assegnare la classe a una richiesta:** `internal/modules/deadlines/classes.go` (`Assign`, `Case.Facts`), chiamato dai moduli che aprono una deroga.
- **Leggere la coda:** `internal/api/deadlines/waivers.go` (`deadlinesQueue`), `internal/modules/deadlines/queue.go` (`List`, `Source`), `sources.go`.
- **Aggiungere una sorgente:** `internal/modules/deadlines/queue.go` (`Register`); esempi in `internal/modules/grc/core/deadlines.go` e `internal/modules/risk/overview/deadlines_register.go`.

## Punti d'ingresso

Rotte in `internal/api/deadlines/waivers.go`:

- `GET|POST /api/v1/waiver-classes`, `PATCH /api/v1/waiver-classes/{id}`: classi di deroga.
- `GET /api/v1/deadlines`: coda unica delle scadenze.
- `POST /api/v1/requirements/exceptions/{ref}/renew`, `POST /api/v1/devsecops/vuln/exceptions/{id}/renew`, `POST /api/v1/devsecops/vuln/plan-steps/{id}/done`: rinnovi e tappe, registrati qui ma con la logica nei moduli proprietari.
- `GET /api/v1/governance/bodies/{id}/to-ratify`: decisioni da ratificare.

Lavori periodici: nessuno. Agganci: `deadlines.Register` è chiamato dai moduli che aggiungono sorgenti alla coda (`grc`, `risk`, `sectest`, `testmgmt`).

## Permessi

- `element.read` per vedere la coda; le righe sono filtrate secondo ciò che chi guarda può vedere (le vulnerabilità richiedono `vuln.read`, `rbac.VulnRead`).
- Creare e modificare le classi richiede `tenant.admin`, `process.admin` o `devsecops.admin` (`canAdminister` in `classes.go`).
- Azioni nel registro: `waiver_class.create`, `waiver_class.update`.
- `tenant.admin` ha `*` e passa ogni controllo: quando supera una regola che a un'altra persona direbbe di no, agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

Nessuna variabile d'ambiente. Le regole sono nelle classi stesse (`waiver_classes`); chi decide una deroga si stabilisce con le regole di «Chi approva» ([docs/who-does-what.md](../../../docs/who-does-what.md)).

## Prove

- Unitarie: `go test ./internal/modules/deadlines/...`
- D'integrazione: `go test -tags devtools -run '^(TestWaiversUniformExceptions)$' ./internal/itest`
- Dal browser: `web/e2e/governance/waivers.spec.ts`

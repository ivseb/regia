# Accesso d'emergenza

L'area permette a chi ha un ruolo marcato «accesso d'emergenza» di elevarsi da sé su un'unità o su un oggetto, con un motivo, per al più quattro ore. Il responsabile dell'unità e chi amministra sono avvisati subito e l'accesso resta «da riesaminare» finché uno di loro non lo chiude con un esito e una nota. Non è l'amministratore d'ufficio (`docs/admin-ex-officio.md`): l'ambito è uno solo e il ruolo non può avere permessi d'amministrazione o di configurazione. Non contiene la definizione dei ruoli (`internal/platform/rbac`, `internal/platform/admin`). La funzione è spenta di partenza: l'organizzazione la accende.

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/emergency/internal/emergencysql/*.sql`.

- Accesso d'emergenza → `emergency_accesses` (persona, ruolo, ambito, motivo, ore, fine, stato del riesame, esito e nota).
- Impostazione dell'organizzazione → `tenant_emergency` (acceso o spento).
- Marca sul ruolo → colonna del ruolo in `roles`; l'elevazione crea un incarico temporaneo in `role_assignments`.
- Letti: `members`, `org_units`, `elements` (ambito e responsabili da avvisare).

## Flussi principali

- **Chiedere l'accesso:** `internal/api/emergency/emergency.go` (`emRequest`), `internal/modules/emergency/request.go` (`Request`, `resolveTarget`, `notifyRequest`), `internal/modules/emergency/internal/emergencysql/`.
- **Riesaminare:** `internal/api/emergency/emergency.go` (`emReviews`, `emReview`), `internal/modules/emergency/review.go` (`List`, `Review`).
- **Accendere la funzione e marcare i ruoli:** `internal/api/emergency/emergency.go` (`emSetEnabled`, `emMarkRole`), `internal/modules/emergency/emergency.go` (`SetEnabled`, `SetRoleMark`), `internal/platform/rbac/external_reviewer.go` (`EmergencyEligible`).
- **Avviso a fine accesso:** `internal/modules/emergency/ended.go` (`RunEnded`, `RemindEndedTenant`).

## Punti d'ingresso

Rotte in `internal/api/emergency/emergency.go`:

- `GET|POST /api/v1/me/emergency-access`: stato, ruoli richiedibili e accessi in corso; richiesta di un accesso.
- `GET /api/v1/emergency-access/reviews`: accessi da riesaminare visibili a chi legge (`status=open|closed`).
- `POST /api/v1/emergency-access/{id}/review`: esito `justified` o `not_justified` con nota.
- `GET|PUT /api/v1/admin/emergency-access`: impostazione dell'organizzazione.
- `PUT /api/v1/admin/roles/{id}/emergency`: marca o toglie la marca sul ruolo.

Lavoro periodico: `RunEnded` (`ended.go`), avviato da `cmd/regia/serve.go` con `intervals.Emergency`: a ogni giro avvisa chi deve riesaminare un accesso finito e ancora aperto. Agganci agli eventi: nessuno.

## Permessi

- Chiedere l'accesso: avere un ruolo marcato come d'emergenza; la marca è ammessa solo se i permessi del ruolo sono di lettura e lavoro sugli elementi (`rbac.EmergencyEligible`).
- Riesaminare: il responsabile dell'unità e chi amministra (`CanReview` in `review.go`); azione nel registro `emergency.review`, e `emergency.request` per la richiesta.
- Accendere la funzione e marcare i ruoli: `tenant.admin` con sessione (`shared.AdminOnly`, `shared.AdminSession`).
- `tenant.admin` ha `*` e passa ogni controllo: quando supera una regola che a un'altra persona direbbe di no, agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Il lavoro periodico è misurato con `telemetry.Job(ctx, "emergency_ended")`: compaiono le serie `regia_job_*` con etichetta `worker="emergency_ended"`. Per il resto valgono le metriche HTTP e del database di `docs/observability.md`.

## Configurazione

- `REGIA_EMERGENCY_INTERVAL` (predefinito 15 minuti): intervallo dell'avviso di fine accesso; zero lo disattiva. `REGIA_WORKERS=off` ferma tutti i lavori.
- Impostazione dell'organizzazione `tenant_emergency` (spento di partenza) e marca di emergenza sui singoli ruoli.
- Durata massima: quattro ore (`MaxHours` in `emergency.go`).

## Prove

- Unitarie: `go test ./internal/modules/emergency/... ./internal/api/emergency/...`
- D'integrazione: `go test -tags devtools -run '^(TestEmergencyAccess)$' ./internal/itest`
- Dal browser: nessuna prova dedicata.

# Governo: organi, sedute e agenda

L'area gestisce gli organi collegiali (comitato investimenti, steering, CAB, comitato rischi…): membri e gruppi, presidente e segretario, quorum, sedute con ordine del giorno, decisioni che chiudono i passi di approvazione, presenze, verbale, correzioni, ratifica delle decisioni prese fuori seduta, proposte al comitato e agenda prenotabile con esiti promessi. Non contiene il motore delle approvazioni (`internal/engine/approval`), né i modelli di change standard (`internal/modules/changemodel`) e il change (`internal/modules/change`), che usano gli organi. Note di sviluppo: [docs/development/governance-bodies.md](../../../docs/development/governance-bodies.md), [docs/development/governance.md](../../../docs/development/governance.md); guida all'agenda: [docs/body-agenda.md](../../../docs/body-agenda.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/governance/internal/govsql/*.sql`.

- Organo → `governance_bodies`, con membri diretti in `governance_body_members`, gruppi in `governance_body_groups` e membri effettivi nella vista `body_effective_members`.
- Seduta → `meetings`, con ordine del giorno in `meeting_items`, presenze in `meeting_attendance`, correzioni in `meeting_decision_corrections`.
- Agenda prenotabile → `meeting_bookings`; proposte al comitato → `meeting_proposals`.
- Approvazioni che gli organi decidono → `approval_requests`, `approval_steps`, `approval_step_assignees`, `approval_policies`, `approval_policy_versions`, condizioni in `approval_conditions`.
- Letti: `members`, `groups`, `group_effective_members`, `role_assignments`, `roles`, `elements`, `element_types`, `ext_demand`, `ext_exception`, `vuln_exceptions`, `delegations`, `config_assignments`, `tenants`, `attachments`, `watchers`.

## Flussi principali

- **Organi e membri:** `internal/api/governance/routes.go` (`/governance/bodies`), `internal/modules/governance/bodies.go`, `bodies_gather.go` (riunire due organi), `bodies_usage.go`.
- **Seduta, decisione e verbale:** `internal/api/governance/routes.go` (`/governance/meetings…`), `internal/modules/governance/meetings.go` (`Decide`), `meetings_records.go`, `minutes.go`, `corrections.go`.
- **Ordine del giorno composto e ratifica:** `internal/api/governance/cab.go` (`compose`), `internal/modules/governance/agenda.go` (`Compose`, `OnDecision`), `ratification.go`, `internal/api/governance/ratification.go`.
- **Agenda prenotabile:** `internal/api/governance/governance_agenda.go`, `internal/modules/governance/slots.go`, `slots_move.go`, `booking.go`, `notices.go`.
- **Calendario:** `internal/api/governance/calendar.go`, `calendar.go`, `calendar_repeat.go`, `calendar_change.go`; indirizzo per Outlook in `calendar_feed.go` e `ics.go`.
- **Proposte al comitato:** `internal/api/governance/governance_proposals.go`, `internal/modules/governance/proposals.go`.

## Punti d'ingresso

Rotte in `internal/api/governance/`:

- `routes.go`: `/api/v1/governance/bodies` (elenco, creazione, `PATCH`, `merge`, `usage`), `/api/v1/governance/meetings` (elenco, lettura, modifica, `status`, `items`, `decision`, `attendance`, `minutes`, `minutes/approve`); `GET /api/v1/portfolio/control-room`, `POST /api/v1/portfolio/scenarios`, `GET /api/v1/portfolio/meetings/{id}/pack`.
- `governance_agenda.go`: `/api/v1/governance/slots`, `…/bodies/{id}/slots`, `…/slots/move`, `…/meetings/{id}/bookings` (con `cancel`, `promise`, `deliver`), `/api/v1/governance/bookings`.
- `calendar.go`: `/api/v1/governance/calendar` (con `{id}/change`, `{id}/cancel`), `/api/v1/governance/calendar-feed`, `…/meetings/{id}/calendar.ics`, `/api/v1/calendar-feeds/{file}` senza sessione.
- `governance_proposals.go`: `/api/v1/governance/requests/{ref}/proposals`, `/api/v1/governance/proposals/{id}/{add,decline,withdraw}`.
- `committees.go`: `POST …/meetings/{id}/items/{element}/correction`, `/api/v1/approval-conditions/{id}` e `…/met`, `…/reopen`.
- `cab.go`, `cab_scope.go`, `cab_file.go`: sedute e fascicoli del CAB sotto `/api/v1/devsecops/cab/…` e i modelli di change `/api/v1/change-models` (logica in `internal/modules/changemodel`).
- `GET /api/v1/governance/bodies/{id}/to-ratify` è registrata anche in `internal/api/deadlines/waivers.go`.

Lavoro periodico: `Service.RunBookingReminders` (`slots.go`), avviato da `cmd/regia/serve.go` con `intervals.Booking`: solleciti degli esiti promessi, il giorno prima e il giorno dopo la data. Agganci in `New` (`bodies.go`): `s.Compose(s.composeRatify)`, `s.OnDecision(PurposeRatify, …)`, `ap.OnOpened(s.enrollOnOpen)`; altri moduli usano `OnDecision` e `Compose` per i propri scopi.

## Permessi

- `element.read` per vedere organi, sedute e agenda.
- `portfolio.admin` (`rbac.PortfolioAdmin`, ruolo «Governo del portafoglio»): gestire organi e sedute; presidente e segretario di un organo gestiscono le sue sedute anche senza, i membri ne gestiscono il calendario (`CanSchedule`).
- `element.write` per prenotare un punto in agenda (`booking.go`).
- Azioni nel registro, per esempio `governance.body.create`, `governance.meeting.create`, `governance.meeting.decision`, `governance.minutes.approve`, `governance.slot.publish`, `governance.proposal.create`, `meeting.decide`, `meeting.correct`.
- `tenant.admin` ha `*` e passa ogni controllo (`engine.ActsAsAdmin`); in seduta la decisione resta comunque dell'organo ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Il lavoro dei solleciti è misurato con `telemetry.Job(ctx, "booking_reminders")`: serie `regia_job_*` con etichetta `worker="booking_reminders"`. Per il resto valgono le metriche HTTP e del database di `docs/observability.md`.

## Configurazione

- `REGIA_BOOKING_INTERVAL` (predefinito 15 minuti): intervallo dei solleciti degli esiti; zero lo disattiva. `REGIA_WORKERS=off` ferma tutti i lavori.
- Quorum, membri e tipo dell'organo si impostano sull'organo; le finestre prenotabili sull'agenda dell'organo.

## Prove

- Unitarie: `go test ./internal/modules/governance/...`
- D'integrazione: `go test -tags devtools -run '^(TestAgendaPublicationAndBooking|TestAgendaPromisedDateAndDelivery|TestSessionsItemContext|TestBodiesMergeTwoBodies|TestBodyQuorumSuspended|TestCommitteesMeeting|TestCommitteesConditions|TestProposalToCommittee|TestRatificationOutOfSession|TestSessionNoticeToParticipants)$' ./internal/itest`
- Dal browser: `web/e2e/governance/bodies-meetings.spec.ts`, `web/e2e/governance/committees.spec.ts`, `web/e2e/governance/committee-meetings.spec.ts`.

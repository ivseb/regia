# Lavoro

Il modulo `work` è il lavoro di base dei team: spazi con epic, story, task e bug, board con colonne dalle fasi del processo e limiti di lavoro in corso (WIP), ordinamento manuale del backlog, sprint come elementi con backlog e burndown, operazioni in blocco, etichette, assenze, ore lavorate e foglio ore con approvazione e correzioni, e l'epic che nasce nello spazio del team quando il team accetta l'impatto di una richiesta. Tipi, processi, campi e relazioni sono dati del motore (`starter/`); il modulo aggiunge viste e azioni. Non contiene il motore del Gantt (`planning`), il piano dei progetti (`projects`) né i costi e le tariffe (`finance`), a cui le ore alimentano i costi. Guide: [docs/development/work.md](../../../docs/development/work.md), [board-team](../../../docs/development/board-team.md), [timesheet-approvals](../../../docs/development/timesheet-approvals.md), [work-types](../../../docs/development/work-types.md).

## Come è diviso

La radice è la facciata: `work.go` registra il modulo nel motore, `provision.go` crea tipi, relazioni e campi, `service.go` riunisce i servizi dei sottopacchetti, `exports.go` riesporta ciò che il resto di Regia usa. Chi sta fuori importa solo `regia/internal/modules/work`.

| Sottopacchetto | Che cosa contiene |
|---|---|
| `core` | servizio di base, permessi, tipi di lavoro e campi, ordinamento frazionario, record della board, supporto all'importazione |
| `teams` | spazi dei team, chiavi, membri, assenze |
| `epic` | epic di un impatto o di una richiesta: creazione, collegamento delle story, avvio, avanzamento |
| `items` | elementi di lavoro, spostamenti, operazioni in blocco con annullamento, «Il mio lavoro», voci di piano, verifica dei difetti, presa in carico |
| `timesheet` | ore lavorate, foglio ore, approvazione, correzioni, report, impostazioni del tempo |
| `board` | board a colonne, limiti WIP, lettura a pagine, vista del team |
| `sprint` | sprint, backlog, burndown |

`core` non importa gli altri; `teams` importa `core`; `epic` importa `core` e `teams`; `items` importa `core`, `teams` ed `epic`; `timesheet` importa `core`, `teams` e `items`; `board` importa `core`, `epic` e `items`; `sprint` importa anche `board`. L'unico legame all'indietro è quello di `teams`, che per creare lo spazio di un team chiede a `board` di applicare il modello di board (`Upstream.ApplyModelToSpace`): lo collega `service.go` e lo verifica `upstream_test.go`.

## Entità e tabelle

- Elementi di lavoro (`elements`, `element_types`, `options`, `spaces`, `space_types`, `field_defs`, `type_fields`): letti e scritti. Spazi e team (`org_units`, `unit_members`, `members`).
- Sprint (`ext_sprint`), bozze della board (`board_drafts`), relazioni di pianificazione e di epic (`relations`, `relation_types`, `ext_work_package`, `ext_plan_activity`, `delivery_impacts`, `assignments`).
- Etichette (`tags`, `element_tags`) e viste (`views`).
- Ore (`work_logs`), fogli ore (`timesheets`) con regole (`time_settings`) e approvazioni (`approval_requests`, `approval_steps`, `delegations`): letti e scritti.
- Assenze (`member_absences`) e operazioni in blocco annullabili (`bulk_commands`): letti e scritti.
- Anomalie e programmi (`shared_defects`, `program_duties`, `program_applications`): letti.

Le query sono in `internal/boardsql` (spazi, board, sprint, epic, blocchi) e `internal/timesql` (ore, fogli, team, assenze). I modelli di partenza sono in `starter/` (`epic_standard.json`, `story_standard.json`, `task_standard.json`, `bug_standard.json`, `sprint_standard.json`, `work_fields.json`).

## Flussi principali

- **Board e spostamento di una carta:** `internal/api/work/routes.go` → `internal/api/work/work.go`, `work_board_team.go` → `board/board.go`, `board/board_team.go`, `board/board_paged.go` → `internal/boardsql`.
- **Backlog, ordine e sprint:** `internal/api/work/work.go` → `core/rank.go` (`canRank` in `core/work.go`), `sprint/sprint.go`, `sprint/burndown.go` → `internal/boardsql`.
- **Epic dall'impatto accettato:** `internal/api/work/work.go` (`POST /api/v1/work/impacts/{ref}/epic`) → `epic/epic.go`, `epic/epic_link.go`, `epic/epic_setup.go` → `internal/boardsql/epic.sql`.
- **Ore e foglio ore:** `internal/api/work/work_tempo.go` → `timesheet/time.go`, `timesheet/timesheet.go`, `timesheet/timesheet_approval.go`, `timesheet/timesheet_correction.go` → `internal/timesql`.
- **Operazioni in blocco:** `internal/api/work/work_manageable.go` e `work.go` → `items/bulk.go` → `internal/boardsql`.

## Punti d'ingresso

Rotte in `internal/api/work/` (registrate da `routes.go`), sotto `/api/v1/work` se non indicato:

- Spazi e board (`work.go`, `work_board_team.go`): `/spaces` (elenco, creazione), `/spaces/{key}/board` con `settings`, `move`, `config`, `draft`, `preview`, `publish`, `/spaces/{key}/items`, `/spaces/{key}/backlog`, `/spaces/{key}/sprints`.
- Sprint: `/sprints/{ref}` (`PATCH`, `start`, `close`, `reopen`, `cancel`, `burndown`).
- Elementi: `/elements/{ref}/rank|assignee|sprint|parent|due|labels|delivery|deletion|move|change-type|time`, `/elements/{ref}/ai-stories` (e `decide`), `/impacts/{ref}/epic`, `/me`, `/labels`; `/api/v1/elements/{id}/watchers`.
- Foglio ore e tempo (`work_tempo.go`): `/timesheet` (`cells`, `copy`, `submit`, `withdraw`, `decide`, `reopen`, `correction`, `pending`), `/time/settings`, `/time/report`, `/time/records`, `DELETE /time/{id}`.
- Team, assenze e blocchi: `/teams` (`PUT /teams/{id}/members`), `/absences`, `/bulk` (`context`, `last`, `undo`).

Aggancio al nucleo (`work.go`, `Register`; i gestori sono nei sottopacchetti): fatti sui tipi epic, sprint, impatto, richiesta e work package. Nessun lavoro periodico proprio.

## Permessi

- `element.read` per leggere; `element.write` per creare e modificare elementi, registrare ore e spostare carte.
- `backlog.rank`: ordinare il backlog di uno spazio (sull'organizzazione o sull'unità del team), distinto dalla pianificazione negli sprint; lo hanno di partenza i ruoli che modificano gli elementi.
- `architecture.write` o `tenant.admin`: creare spazi e gestire i membri dei team (`teams/teams.go`, `teams/spaces.go`).
- `finance.write` o `tenant.admin`: regole del tempo, approvazione, correzioni e ore di altre persone (`canAdminTime` in `timesheet`); `finance.read` per costi nel rapporto del tempo.
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)): per esempio il proprio foglio ore. Azioni registrate, tra le altre: `sprint.update`, `board.settings`, `board.publish`, `timesheet.submit`, `timesheet.reopen`, `time.settings`, `team.member`, `absence.create`.

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna variabile d'ambiente propria. Impostazioni dell'organizzazione: regole del tempo (`time_settings`: approvazione, approvatore, blocco, massimo di ore al giorno, da `PUT /api/v1/work/time/settings`) e configurazione della board di ogni spazio (bozza e pubblicazione).

## Prove

- Unitarie: `go test ./internal/modules/work/... ./internal/api/work/...`
- Integrazione: `go test -tags devtools -run '^(TestWorkManagement|TestBoardTeam|TestTimesheetApprovals|TestWorkManageableFromTab|TestWorkTypes|TestApprovedHoursCanBeFixed)$' ./internal/itest`
- Browser: `web/e2e/work/board.spec.ts`, `web/e2e/work/kanban-board.spec.ts`, `web/e2e/work/timesheet-approvals.spec.ts`, `web/e2e/work/work-types.spec.ts`.

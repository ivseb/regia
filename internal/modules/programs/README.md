# Programmi

Il modulo `programs` coordina i programmi senza duplicare team e incarichi. Un programma è un'unità dell'organigramma (`org_units`) con scadenza, che riunisce persone, richieste e progetti già presenti, con la sintesi che l'organizzazione sceglie di pubblicare. Contiene anche le anomalie condivise tra programma e team. Non contiene l'organigramma e gli incarichi sulle unità (`organization`), il piano di collaudo (`testmgmt`) né le righe del portafoglio (`portfolio`). La guida è in [docs/development/programs.md](../../../docs/development/programs.md).

## Entità e tabelle

- Programma (`org_units`, tramite la funzione `live_programs()`): letto e configurato.
- Incarichi sul programma (funzione `program_duties(persona)`, da `role_assignments`, `unit_members`, `groups`): letti per dire cosa può fare la persona.
- Applicazioni del programma e team (`program_applications`): lette e scritte dalla configurazione.
- Spazi del programma (`program_spaces`): board e documentazione collegati. Letti e scritti.
- Partecipazioni e sintesi pubblicate (`program_participants`, `program_publications`): scritte da «Assegna richiesta o progetto».
- Anomalia condivisa (`shared_defects`, `defect_updates`, `defect_checks`): un bug visto da programma e team; verifiche funzionali. Letta e scritta.
- Elementi collegati (`elements`, `ext_application`, `spaces`, `members`, `roles`): letti; il bug è un elemento creato nello spazio del team.
- Collaudo (`test_sets`, `test_set_items`, `test_runs`, `test_defects`, `acceptance_targets`, `acceptance_conditions`): letti per mostrare piani e prove assegnate.

Le query sono in `internal/programsql` (`programs.sql`, `overview.sql`, `defects.sql`).

## Flussi principali

- **Configurare un programma:** `internal/api/programs/routes.go` → `internal/api/programs/org_programs.go` → `programs.go` (`Save`, anche con `preview`) → `internal/programsql/programs.sql`.
- **Pubblicare la sintesi e assegnare partecipanti:** `internal/api/programs/org_programs.go` (`POST …/items`) → `overview.go` (`Publish`) → `internal/programsql/overview.sql`.
- **Panoramica e elenchi:** `internal/api/programs/org_programs.go` → `overview.go` (`Overview`, `Items`, `Configuration`) → `internal/programsql/overview.sql`.
- **Segnalare e far avanzare un'anomalia:** `internal/api/programs/shared_defects.go` → `defects.go` (`ReportDefect`, `ChangeDefect`, `Evidence`) → `internal/programsql/defects.sql`.

## Punti d'ingresso

Rotte registrate da `internal/api/programs/routes.go`, tutte con la sola sessione di un membro (`SessionOnly`: niente token personali né OAuth):

- `GET /api/v1/org/programs`: panoramica; `GET /api/v1/org/programs/items`: richieste e progetti (richiede `element.read`).
- `GET|POST /api/v1/org/programs/configuration`: legge e salva la configurazione (con anteprima degli accessi).
- `POST /api/v1/org/programs/items`: assegna una richiesta o un progetto a programmi, con la sintesi.
- `GET|POST /api/v1/work/defects`: elenco e segnalazione di anomalie; `POST /api/v1/work/defects/{id}/updates`: aggiornamenti e verifiche.
- `POST /api/v1/work/defects/{id}/evidence`, `GET /api/v1/work/defects/evidence/{id}`: prove allegate.

Nessun lavoro periodico né aggancio agli eventi del nucleo.

## Permessi

- `element.read`: elenco di richieste e progetti del programma.
- `tenant.admin`: configurare i programmi, pubblicare le sintesi e assegnare richieste e progetti (controllo esplicito in `overview.go` e `programs.go`). Quando agisce l'amministratore la motivazione è obbligatoria e finisce nel registro come `area.publish` o `area.share`; vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md).
- Le anomalie seguono gli incarichi sul programma (lettura, coordinamento, business, collaudo, sviluppo) calcolati da `program_duties`; il registro riceve `defect.report`.
- Gli incarichi sulle unità sono definiti in `internal/platform/rbac/rbac.go` (`UnitRoles`).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna variabile d'ambiente. La configurazione di ogni programma (visibilità, applicazioni, incarichi) si imposta dalla pagina **Configura i programmi**.

## Prove

- Unitarie: `go test ./internal/modules/programs/...`
- Integrazione: `go test -tags devtools -run '^(TestProgramVisibility|TestSharedDefect|TestProgramAcceptancePlan|TestBusinessRunAndCondition|TestProgramGroupRevocation|TestSharedDefectTwoCases)$' ./internal/itest`
- Browser: `web/e2e/programs/programs.spec.ts` e `web/e2e/programs/scope.spec.ts`.

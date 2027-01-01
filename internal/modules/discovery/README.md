# Discovery

L'area è lo spazio che precede il demand: interviste, documenti e note raccolti da un gruppo ristretto, un documento con scelte e cose che servono, e bozze che, una volta confermate, diventano richieste di demand o un progetto. Tiene fonti, note versionate, accessi, pubblicazioni e sintesi, fuori dal grafo operativo. Non contiene il demand e il progetto che ne nascono (`internal/modules/demand`, `internal/modules/projects`), né il fornitore del modello AI (`internal/ai`). Il modulo è spento di partenza. Note di sviluppo: [docs/development/discovery.md](../../../docs/development/discovery.md); guida: [docs/guide/13-discovery.md](../../../docs/guide/13-discovery.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/discovery/internal/discoverysql/*.sql` (`assistant.sql`, `chat.sql`, `document.sql`, `lookup.sql`, `naming.sql`, `notebook.sql`, `notes.sql`, `people.sql`, `picture.sql`, `publish.sql`, `request_document.sql`, `space.sql`, `suggestions.sql`).

- Discovery → `discoveries` (titolo, obiettivo e chi li ha scritti, proprietario, revisione, archiviata); impostazioni → `discovery_config` (chi può creare, repository ammessi) e `discovery_creators` (persone, gruppi e reparti scelti).
- Fonti → `discovery_sources` (interviste, note, documenti, verbali; versionate, con riservatezza); dati di una fonte → `discovery_materials`.
- Documento → `discovery_topics` (cose da capire, con il testo e le fonti citate), `discovery_topic_versions`, `discovery_leads` (piste), `discovery_decisions`, `discovery_needs`; bozze di richiesta → `discovery_notes`.
- Accessi → incarichi in `role_assignments` con i ruoli di sistema `discovery_reader`, `discovery_editor`, `discovery_publisher` (`assignments.go`); motivo di un intervento d’ufficio → `discovery_overrides`.
- Esiti → `discovery_publications`, `discovery_transfers`, `project_requests`, `project_briefs`; approvazioni dello stage-gate → `discovery_gates`.
- Assistente → `discovery_readings` e `discovery_suggestions` (che cosa è uscito da una fonte), `discovery_lookups` (domande al codice, anche «dove tocca un lavoro»), `discovery_chats` e `discovery_messages` (conversazioni personali), `discovery_pictures` e `discovery_picture_marks` (il quadro e le scelte delle persone), `discovery_documents` e `discovery_document_edits` (il documento e ciò che le persone ne hanno cambiato), `discovery_uses` (spesa).
- Ultima revisione vista da ciascuno → `discovery_reads`.
- Letti: `members`, `groups`, `org_units`, `roles`, `elements`, `relations`, `relation_types`, `ext_capability`, `approval_requests`, `approval_conditions`, `integrations`, `connector_repositories`.

## Flussi principali

- **Creare e gestire una Discovery:** `internal/api/discovery/discovery.go` (`discoveryHTTP`, azioni `create`, `remove`, `archive`, `invite`), `internal/modules/discovery/assignments.go`, `internal/modules/discovery/internal/discoverysql/people.sql`.
- **Fonti e note:** `internal/api/discovery/discovery_edit.go` (azioni `source`, `note`), `internal/modules/discovery/discovery.go` (`Proposal`, `Valid`), `edit_queries.go`, `topics.go`.
- **Quaderno e documento:** `internal/api/discovery/discovery_notebook.go`, `discovery_document.go`; `internal/modules/discovery/notebook.go`, `document.go`.
- **Dal candidato alla richiesta o al progetto:** `internal/api/discovery/discovery_publish.go` (azioni `publish`, `project`, `transfer`), `internal/modules/discovery/publish_queries.go`.
- **Assistente:** `internal/api/discovery/assistant_edit.go`, `reader.go`, `picture.go`, `picture_edit.go`, `request_document.go`, `request_document_edit.go`, `document_writer.go`, `naming.go`, `lookup.go`, `reach.go`, `discovery_ai.go`; `internal/modules/discovery/assistant.go`, `picture.go`, `reach.go`; il lavoro con il modello è in `internal/ai/discovery`.

## Punti d'ingresso

Rotte in `internal/api/discovery/discovery.go`, tutte sotto `/api/v1/discovery` e smistate per azione dal corpo della richiesta:

- `GET|POST /api/v1/discovery`: elenco e creazione.
- `GET|PUT /api/v1/discovery/settings`: chi può creare e quali repository si leggono (`config.go`), solo per chi amministra.
- `GET|POST /api/v1/discovery/{id}`: lettura e azioni sulla Discovery.
- `GET /api/v1/discovery/{id}/history/{entry}`: versione precedente di una fonte o nota.
- `POST /api/v1/discovery/{id}/assist`: domande, riordino di un argomento, domande per un incontro.
- `GET /api/v1/discovery/{id}/suggestions`, `GET /api/v1/discovery/{id}/chats`, `GET|DELETE /api/v1/discovery/{id}/chats/{chat}`: proposte e conversazioni.

Con il modulo spento le rotte rispondono 404. Lavoro periodico: `RunReadings` (`reader.go`) legge il materiale in coda, scrive il quadro e fa le ricerche nel codice. Agganci agli eventi: nessuno.

## Permessi

- Nessun permesso `rbac` dedicato: l'accesso a una Discovery è un incarico (`discovery_reader`, `discovery_editor`, `discovery_publisher`, in `rbac.DiscoveryRoles`), oltre al proprietario; lo calcola la funzione del database `discovery_access_of`.
- Solo persone con sessione da browser: token API e OAuth sono rifiutati (`discoverySession`).
- Creare richiede `tenant.admin`, oppure di poter aprire una richiesta o, se l'organizzazione lo preferisce, di essere tra i creatori scelti (`discovery_can_create`); pubblicare richiede `element.write` (e il modulo demand acceso); creare un progetto richiede `projects.plan`; usare le applicazioni nel contesto richiede `element.read`.
- `tenant.admin` vede sempre tutto, fonti personali comprese, senza motivo (funzione `discovery_admin`): la prima apertura di una Discovery a cui non partecipa resta nel registro anche se avviene dalla chat (`RecordAdminRead`, `discovery.admin_read`). Quando supera i diritti del proprio incarico deve indicare un motivo, una volta per sessione (`rights.go`, `discovery.override`) ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Il lavoro `discovery_readings` compare nelle serie `regia_job_*`. Per il resto valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

- Il modulo `discovery` va acceso per l'organizzazione (`PUT /api/v1/tenant/modules`).
- L'AI segue l'impostazione dell'organizzazione, e si possono spegnere le singole funzioni.
- `REGIA_DISCOVERY_INTERVAL` (30 secondi): ogni quanto si guarda se c'è materiale da leggere; zero disattiva il lavoro.
- **Configurazione → Discovery**: chi può creare e repository ammessi. Di partenza non c'è niente da impostare.

## Prove

- Unitarie: `go test ./internal/modules/discovery/... ./internal/api/discovery/...`
- D'integrazione: `go test -tags devtools -run '^(TestDiscoveryAdmin.*|TestDiscoveryIsolationAndPublication|TestDiscoveryBranches|TestDiscoveryContextRevocation|TestDiscoveryWithoutCatalogCode|TestDiscoveryAccessIsAssignment|TestDiscoveryNotebook.*|TestDiscoveryReadingAndVerdicts|TestDiscoverySpendLimit|TestDiscoveryConversations|TestDiscoveryTidyAndPrepare|TestDiscoveryLookup|TestDiscoveryReach.*|TestDiscoveryPicture.*|TestDiscoveryName.*|TestDiscoveryDocument.*|TestDiscoveryTransferKeepsEverything)$' ./internal/itest`
- Dal browser: `web/e2e/discovery/` (`notebook.spec.ts`, `document.spec.ts`, `assistant.spec.ts`, `reach.spec.ts`, `discovery.spec.ts`, `brief.spec.ts`, `project-brief.spec.ts`).

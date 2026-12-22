# Discovery

L'area è lo spazio che precede il demand: interviste, documenti e note raccolti da un gruppo ristretto, un documento con scelte e cose che servono, e bozze che, una volta confermate, diventano richieste di demand o un progetto. Tiene fonti, note versionate, accessi, pubblicazioni e sintesi, fuori dal grafo operativo. Non contiene il demand e il progetto che ne nascono (`internal/modules/demand`, `internal/modules/projects`), né il fornitore del modello AI (`internal/ai`). Il modulo è spento di partenza. Note di sviluppo: [docs/development/discovery.md](../../../docs/development/discovery.md); guida: [docs/guide/13-discovery.md](../../../docs/guide/13-discovery.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/discovery/internal/discoverysql/*.sql` (`assistant.sql`, `document.sql`, `notebook.sql`, `notes.sql`, `people.sql`, `publish.sql`, `space.sql`).

- Discovery → `discoveries` (titolo, obiettivo, proprietario, revisione, archiviata); impostazioni → `discovery_config` (chi può creare, repository ammessi).
- Fonti → `discovery_sources` (interviste, note, documenti, verbali; versionate, con riservatezza); dati di una fonte → `discovery_materials`.
- Documento → `discovery_topics` (cose da capire, con il testo e le fonti citate), `discovery_topic_versions`, `discovery_leads` (piste), `discovery_decisions`, `discovery_needs`; bozze di richiesta → `discovery_notes`.
- Accessi → incarichi in `role_assignments` con i ruoli di sistema `discovery_reader`, `discovery_editor`, `discovery_publisher` (`assignments.go`); accesso d'emergenza → `discovery_overrides`.
- Esiti → `discovery_publications`, `discovery_transfers`, `project_requests`, `project_briefs`; approvazioni dello stage-gate → `discovery_gates`.
- Letture e sintesi per persona → `discovery_reads`, `discovery_summaries`.
- Letti: `members`, `groups`, `org_units`, `roles`, `elements`, `relations`, `relation_types`, `ext_capability`, `approval_requests`, `approval_conditions`, `integrations`, `connector_repositories`.

## Flussi principali

- **Creare e gestire una Discovery:** `internal/api/discovery/discovery.go` (`discoveryHTTP`, azioni `create`, `settings`, `grant`, `remove`, `archive`, `invite`), `internal/modules/discovery/assignments.go`, `internal/modules/discovery/internal/discoverysql/people.sql`.
- **Fonti e note:** `internal/api/discovery/discovery_edit.go` (azioni `source`, `note`), `internal/modules/discovery/discovery.go` (`Proposal`, `Valid`), `edit_queries.go`, `topics.go`.
- **Quaderno e documento:** `internal/api/discovery/discovery_notebook.go`, `discovery_document.go`; `internal/modules/discovery/notebook.go`, `document.go`.
- **Dal candidato alla richiesta o al progetto:** `internal/api/discovery/discovery_publish.go` (azioni `publish`, `project`, `transfer`), `internal/modules/discovery/publish_queries.go`.
- **Analisi con l'AI:** `internal/api/discovery/discovery_ai.go` (`discoveryAssist`), `discovery_context.go`, `discovery_related.go`, `internal/modules/discovery/ai_queries.go`.

## Punti d'ingresso

Rotte in `internal/api/discovery/discovery.go`, tutte sotto `/api/v1/discovery` e smistate per azione dal corpo della richiesta:

- `GET|POST /api/v1/discovery`: elenco, creazione, impostazioni.
- `GET|POST /api/v1/discovery/{id}`: lettura e azioni sulla Discovery.
- `GET /api/v1/discovery/{id}/history/{entry}`: versione precedente di una fonte o nota.
- `POST /api/v1/discovery/{id}/assist`: analisi con il modello.

Con il modulo spento le rotte rispondono 404. Lavori periodici e agganci agli eventi: nessuno.

## Permessi

- Nessun permesso `rbac` dedicato: l'accesso a una Discovery è un incarico (`discovery_reader`, `discovery_editor`, `discovery_publisher`, in `rbac.DiscoveryRoles`), oltre al proprietario; lo calcola la funzione del database `discovery_access_of`.
- Solo persone con sessione da browser: token API e OAuth sono rifiutati (`discoverySession`).
- Creare richiede `tenant.admin` o essere tra i creatori in `discovery_config`; pubblicare richiede `element.write` (e il modulo demand acceso); creare un progetto richiede `projects.plan`; usare le applicazioni nel contesto richiede `element.read`.
- `tenant.admin` ha `*` ma qui entra con l'accesso d'emergenza (`override`): motivazione obbligatoria, dura 15 minuti, legato alla sessione e tracciato nel registro ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

- Il modulo `discovery` va acceso per l'organizzazione (`PUT /api/v1/tenant/modules`).
- L'AI segue l'impostazione dell'organizzazione, senza interruttore proprio.
- `REGIA_DISCOVERY_INDEX` (predefinito attivo): conserva localmente le impronte della discovery dei repository.
- Impostazioni nella Discovery: creatori e repository ammessi (`discovery_config`).

## Prove

- Unitarie: `go test ./internal/modules/discovery/... ./internal/api/discovery/...`
- D'integrazione: `go test -tags devtools -run '^(TestDiscoveryIsolationAndPublication|TestDiscoveryBranches|TestDiscoveryContextRevocation|TestDiscoveryWithoutCatalogCode|TestDiscoveryAccessIsAssignment|TestDiscoveryNotebook.*|TestDiscoveryDocument|TestDiscoveryTransferKeepsEverything)$' ./internal/itest`
- Dal browser: `web/e2e/discovery/` (`notebook.spec.ts`, `document.spec.ts`, `discovery.spec.ts`, `brief.spec.ts`, `project-brief.spec.ts`).

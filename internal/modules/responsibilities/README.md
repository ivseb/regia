# Responsabilità

Il modulo `responsibilities` legge e scrive ciò che serve alla pagina «Responsabilità» e a «Chi fa cosa»: le regole di governo dell'organizzazione (per esempio documenti controllati con firme indipendenti), i riesami in sospeso dell'amministratore, la fotografia di gruppi, organi, firmatari nominativi e incarichi coperti da meno di due persone, e la copertura dei ruoli (chi può compiere ogni azione dei moduli accesi). Non contiene i permessi e i ruoli (`internal/platform/rbac`), le approvazioni (`internal/engine/approval`) né l'assegnazione dei ruoli alle persone (`internal/api/access`, `internal/api/organization`). Guide: [docs/who-does-what.md](../../../docs/who-does-what.md) e [docs/development/who-does-what.md](../../../docs/development/who-does-what.md).

## Entità e tabelle

- Regole di governo (`responsibility_rules`, con un numero di revisione contro le scritture concorrenti): lette e scritte.
- Riesami dell'amministratore (`admin_reviews`): le operazioni d'ufficio da rivedere; letti e chiusi da un secondo amministratore.
- Ruoli dell'organizzazione (`roles`, `role_assignments`): letti per la copertura; il modello operativo vi aggiunge `ops_hub`, `ops_program`, `ops_stream`, `data_owner` (senza permessi) e rinomina alcuni incarichi di compliance e rischi.
- Persone e gruppi (`members`, `groups`, `group_effective_members`, `unit_members`): letti per contare chi copre un incarico.
- Organi di governo (`governance_bodies`, funzione `body_effective_members`): letti per quorum e votanti in comune.
- Firmatari nominativi (`approval_policies`) e sostituti (`delegations`): letti.
- Incarichi di configurazione (`config_assignments`) e `elements`/`element_types`: letti.

Le query sono in `internal/responsibilitiessql` (`organization.sql`, `duties.sql`).

## Flussi principali

- **Leggere e salvare le regole di governo:** `internal/api/responsibilities/routes.go` → `internal/api/responsibilities/responsibilities.go` → `organization.go` (`Organization`, `SaveRules`) → `internal/responsibilitiessql/organization.sql`.
- **Chiudere un riesame:** `internal/api/responsibilities/responsibilities.go` (azione `review`) → `organization.go` (`ReviewDone`) → `internal/responsibilitiessql/organization.sql`.
- **«Chi fa cosa»:** `internal/api/responsibilities/who_does_what.go` (`chiFaCosa`) → `duty_queries.go` (`LoadDutyHolders`, `LoadRolesWithPerms`, `ProjectManagers`) → `internal/responsibilitiessql/duties.sql`; i conti usano `rbac.Duties`.
- **«A chi lo chiedo»:** `internal/api/responsibilities/who_does_what.go` (`whoCan`) e `who_grants.go` (`grantors`).

## Punti d'ingresso

Rotte in `internal/api/responsibilities/`:

- `GET|POST /api/v1/admin/responsibilities` (`who_does_what.go`): panoramica e operazioni `rules`, `review`, `tom`; solo `tenant.admin`.
- `GET /api/v1/admin/who-does-what`: copertura di ogni azione, con ruoli, persone e vuoti; solo `tenant.admin`.
- `GET /api/v1/who-can?perm=…`: chi può compiere un'azione e chi concede il ruolo; richiede `element.read`.
- `GET /api/v1/grantors` (`who_grants.go`): fino a tre nomi di chi concede ruoli e deleghe, per il messaggio «chiedilo a …».

Nessun lavoro periodico né aggancio agli eventi del nucleo.

## Permessi

- `tenant.admin`: tutte le rotte `/api/v1/admin/...`. Le modifiche a regole e modello operativo sono messe in coda come riesame di un altro amministratore (`engine.QueueAdminReview`).
- `element.read`: `who-can` e `grantors` (aperta a chi è nell'organizzazione).
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)). Azioni registrate: `responsibilities.rules`, `responsibilities.review`, `responsibilities.tom`.
- Chi conta come copertura: membri attivi (non fornitori) con un ruolo che dà il permesso; il ruolo con `*` (amministratore) non conta.

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna variabile d'ambiente. Le regole di governo sono impostazioni dell'organizzazione (`responsibility_rules`), salvate dalla pagina **Responsabilità**.

## Prove

- Unitarie: `go test ./internal/modules/responsibilities/... ./internal/api/responsibilities/... ./internal/platform/rbac/...`
- Integrazione: `go test -tags devtools -run '^(TestAdminOpensConfidentialByOffice|TestApprovalAllOrOne|TestKnowledgePlus)$' ./internal/itest`
- Browser: nessuna cartella dedicata in `web/e2e/`.

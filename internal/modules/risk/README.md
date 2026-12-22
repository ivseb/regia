# Rischi, fornitori ICT e incidenti

Il modulo `risk` è la parte di GRC dei rischi, delle terze parti e degli incidenti: rischi ICT valutati su una matrice configurabile (inerente e residuo, trattamento, accettazione approvata), fornitori ICT con contratti, applicazioni servite e registro delle informazioni, incidenti con timeline, classificazione per schemi normativi, notifiche normative con scadenze, postmortem e azioni correttive. Nessun contenuto è nel codice: matrici, livelli, schemi e scadenze arrivano da `starter/` e si modificano per organizzazione; i testi delle norme non ci sono, solo riferimenti. Non contiene le violazioni dei dati personali (segno e notifica al Garante: [`privacy`](../privacy/README.md)) né le vulnerabilità (`devsecops`). Guida: [docs/development/grc.md](../../../docs/development/grc.md).

## Come è diviso

La radice è la facciata: `risk.go` registra il modulo sul nucleo (fatti, azioni, pacchetti di partenza), `provision.go` prepara spazi, tipi e ruoli dell'organizzazione, `service.go` riunisce i servizi dei sottopacchetti, `exports.go` riesporta ciò che il resto di Regia usa. Chi sta fuori importa solo `regia/internal/modules/risk`.

| Sottopacchetto | Che cosa contiene |
|---|---|
| `core` | servizio di base, costanti dei tipi, ruoli e relazioni, payload dei rischi, query dei quattro occhi e del menu, normative |
| `providers` | fornitori ICT, contratti, registro delle informazioni, applicazioni servite, entità; impostazioni e colonne del registro |
| `config` | matrici, schemi di classificazione, impostazioni, pacchetto di configurazione |
| `incidents` | incidenti, timeline, classificazione, notifiche normative, crisi, azioni correttive |
| `notices` | modello DORA, precompilazione, bozze con versioni, correzioni degli invii |
| `risks` | registro dei rischi, valutazione, accettazione, collegamenti |
| `overview` | cruscotto e scadenze |

`core` non importa gli altri. `providers` e `config` importano `core`; `incidents` importa `core` e `config`; `notices` importa `core`, `providers`, `config` e `incidents`; `risks` importa `core` e `config`; `overview` importa tutti tranne `notices`. Due punti d'innesto all'indietro: `incidents` chiama in avanti `notices` (`VoluntaryOptions`, `AddDraftVersion`) attraverso l'interfaccia `Upstream`, che `newService()` collega al servizio del modulo; `upstream_test.go` prova che ogni suo metodo ha un'implementazione.

## Entità e tabelle

- Rischio (`elements` di tipo `risk` con `ext_risk`): letto e scritto; matrici (`risk_matrices`) e impostazioni (`risk_settings`).
- Fornitore ICT (`ext_ict_provider`), contratti (`ict_contracts`, `ict_contract_applications`, `ict_contract_entities`) e entità del gruppo (`ict_entities`): letti e scritti.
- Incidente (`ext_incident`, `incident_events` per la timeline, `incident_schemes` per la classificazione): letti e scritti.
- Notifiche normative e bozze (`regulatory_notifications`, `regulatory_notification_drafts`) e normative attive (`tenant_regulations`): lette e scritte.
- Accettazione del rischio (`approval_policies` con politica `@risk_acceptance`, richieste del motore delle approvazioni).
- Collegamenti (`relations`, `relation_types`): `provided_by`, `incident_impacts`, `materializes`, `corrective_for`.
- Ruoli e gruppi (`roles`, `groups`) e `space_types`: letti per le assegnazioni e gli spazi.

Le query sono in `internal/risksql` e `internal/incidentsql` (dentro la cartella del modulo). I modelli di partenza sono in `starter/` (`risk_standard.json`, `risks_standard.json`, `ict_provider_standard.json`, `incident_standard.json`).

## Flussi principali

- **Valutare e accettare un rischio:** `internal/api/risk/routes.go` → `internal/api/risk/risk.go` → `risks/risks.go`, `core/risk_records.go` → `internal/risksql`; l'accettazione passa da `ActionAcceptance` (`risks/risks_acceptance.go`).
- **Fornitore, contratto, registro delle informazioni:** `internal/api/risk/risk_entities.go` → `providers/providers.go`, `providers/entities.go` → `internal/risksql`.
- **Incidente e classificazione:** `internal/api/risk/risk.go` → `incidents/incidents.go`, `incidents/incident_records.go` → `internal/incidentsql`.
- **Vista di crisi di un incidente:** `internal/api/risk/risk.go` (`incidentCrisis`) → `incidents/crisis.go`.
- **Notifiche normative:** `internal/api/risk/risk_drafts.go` → `notices/notification_drafts.go`, `notices/notification_corrections.go`, `overview/deadlines_register.go` → `internal/incidentsql`.
- **Scadenze:** `cmd/regia/serve.go` → `overview/deadlines.go` (`RunDeadlines`) → `internal/incidentsql`.

## Punti d'ingresso

Rotte registrate da `internal/api/risk/routes.go`:

- Rischi: `GET /api/v1/risk/dashboard`, `GET|POST /api/v1/risks` (anche `.csv`, `linkable`), `GET|PATCH /api/v1/risks/{ref}`, `links`, `acceptance`.
- Fornitori e contratti: `/api/v1/ict/providers` (elenco, creazione, `{ref}`, `applications`, `contracts`), `/api/v1/ict/contracts`, `/api/v1/ict/applications/{ref}/providers`, `/api/v1/ict/register.csv`, `/api/v1/ict/entities`.
- Incidenti: `/api/v1/incidents` (elenco, creazione, `{ref}` con `crisis`, `links`, `events`, `classify`, `postmortem`, `actions`, `voluntary-notifications`).
- Notifiche normative: `/api/v1/regulatory-notifications` (elenco, `{id}` con `draft`, `drafts`, `submit`, `not-required`, `template`); `GET|PUT /api/v1/regulations`.
- Configurazione: `GET /api/v1/risk-config`, `PUT .../matrices/{key}`, `settings`, `acceptance-policy`, `schemes/{key}`, `POST .../schemes/preview`, `GET .../export`, `POST .../import`.

Aggancio al nucleo (`risk.go` della radice): fatti sui tipi rischio, incidente, fornitore e applicazione; azioni `risk_acceptance` e `incident_stage`. Lavoro periodico: `RunDeadlines` (`overview/deadlines.go`), ogni `REGIA_RISK_INTERVAL` (15 minuti): avvisi una sola volta per contratti ICT in scadenza, revisioni e trattamenti dei rischi, accettazioni scadute (il rischio torna da valutare) e notifiche normative vicine o oltre la scadenza.

## Permessi

- Lettura: `risk.read`, `incident.read`, `provider.read` (un permesso per tipo; chi gestisce il modulo legge, il revisore con `audit.read` vede tutto). Senza, si vedono solo gli oggetti che si segnalano, si possiedono o si devono approvare.
- `risk.admin`: rischi, matrici, fornitori, contratti, registro delle informazioni e configurazione; ruolo `risk_manager`.
- `incident.manage`: classificazione, timeline, notifiche normative e postmortem; ruolo `incident_manager`.
- `risk.report`: segnalare rischi e incidenti senza poter modificare gli elementi (ruolo «Sicurezza operativa»).
- Definiti in `internal/platform/rbac/risk.go` e `internal/platform/rbac/reads.go`.
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

`RunDeadlines` usa `telemetry.Job`: `regia_job_runs_total`, `regia_job_errors_total`, `regia_job_items_total` (avvisi inviati) e `regia_job_duration_seconds` con l'etichetta del lavoro `risk_deadlines`. Per il resto valgono le metriche HTTP e del database di [docs/observability.md](../../../docs/observability.md).

## Configurazione

- `REGIA_RISK_INTERVAL`: frequenza del controllo delle scadenze (di serie `15m`; zero lo disattiva), in `internal/platform/config/workers.go`; con `REGIA_WORKERS=off` nessun lavoro parte.
- Impostazioni dell'organizzazione: matrici e livelli, politica di accettazione, schemi di classificazione, normative attive, colonne del registro delle informazioni (rotte `risk-config` e `regulations`).
- Le rotte `risk`, `risks`, `ict`, `incidents` e `regulatory-notifications` appartengono al modulo «Conformità, rischi e incidenti» (`internal/api/shared/modules.go`): con quel modulo spento rispondono 404.

## Prove

- Unitarie: `go test ./internal/modules/risk/... ./internal/api/risk/...`
- Integrazione: `go test -tags devtools -run '^(TestGRCRisks|TestWave1Governance|TestWave2Crisis|TestViolationSeenFromIncident)$' ./internal/itest`
- Browser: `web/e2e/governance/risks-entities-notifications.spec.ts`, `web/e2e/governance/risks-regulations.spec.ts`, `web/e2e/governance/crisis-view.spec.ts`, `web/e2e/settings/incident-resolution.spec.ts`.

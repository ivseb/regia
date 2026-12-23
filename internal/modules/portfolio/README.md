# Portafoglio

Il modulo `portfolio` valuta e ordina le richieste: scorecard configurabili e versionate per organizzazione, punteggio pesato, graduatoria con obblighi normativi in testa, linea di budget e ordine manuale, scenari di taglio e piano dei benefici (valore atteso e osservato). Non contiene il flusso della richiesta (`demand`, vedi [docs/development/demand.md](../../../docs/development/demand.md)), il budget e i costi (`finance`) né le pagine della cabina e delle sedute: quelle sono in `internal/api/governance`.

## Entità e tabelle

- Scorecard e versioni (`scorecards`): definizione dei criteri, bozza e versione pubblicata. Lette e scritte.
- Risultati di punteggio (`scorecard_results`): il punteggio dato a una richiesta per versione. Letti e scritti.
- Impostazioni della graduatoria (`portfolio_settings`): obblighi in testa, ruoli che possono spostare, budget. Lette e scritte.
- Scenari (`portfolio_scenarios`): nome, linea di taglio e budget; al massimo 20 per organizzazione. Letti e scritti.
- Piano dei benefici (`value_plans`) e osservazioni (`value_observations`): atteso e misurato dopo la produzione, con decisione dello sponsor. Letti e scritti.
- Richieste e loro dati (`elements`, `ext_demand`, `delivery_impacts`, `spaces`, `options`, `element_types`): letti per costruire la graduatoria.
- Budget e esercizi (`budgets`, `budget_lines`, `budget_allocations`, `fiscal_years`, `finance_settings`): letti per plafond e residuo.
- Ruoli sull'elemento (`roles`, `role_assignments`, `groups`, `members`): letti per sapere chi può valutare o spostare.

Le query sono in `internal/portfoliosql` (`scorecard.sql`, `ranking.sql`, `scenario.sql`, `value.sql`, `control_room.sql`, `provision.sql`). Il modello iniziale della scorecard è in `starter/scorecard_portfolio.json`.

## Flussi principali

- **Pubblicare una scorecard:** `internal/api/portfolio/routes.go` → `internal/api/portfolio/portfolio.go` → `scorecard.go` (`SaveDraft`, `Publish`) → `internal/portfoliosql/scorecard.sql`.
- **Valutare una richiesta:** `internal/api/portfolio/portfolio.go` (`getEvaluation`, `scoreRequest`) → `scorecard.go` (`Evaluation`, `Score`) → `internal/portfoliosql/scorecard.sql`.
- **Graduatoria e spostamento manuale:** `internal/api/portfolio/portfolio.go` (`getRanking`, `moveInRanking`) → `ranking.go` (`RankingFor`, `markMovable`) e `manual_order.go` (`Move`) → `internal/portfoliosql/ranking.sql`.
- **Scenari della cabina:** `internal/api/governance/control_room.go` → `scenario.go` (`SaveScenario`, `DeleteScenario`) → `internal/portfoliosql/scenario.sql`.
- **Benefici:** `internal/api/portfolio/outcome.go` → `value_queries.go` → `internal/portfoliosql/value.sql`.

## Punti d'ingresso

Rotte in `internal/api/portfolio/routes.go`:

- `GET /api/v1/scorecards`, `GET /api/v1/scorecards/{key}`: elenco e dettaglio con le versioni.
- `PUT|DELETE /api/v1/scorecards/{key}/draft`, `POST /api/v1/scorecards/{key}/publish`: salva o scarta la bozza, pubblica.
- `GET|POST /api/v1/demand/requests/{ref}/evaluation`: legge e registra il punteggio di una richiesta.
- `GET /api/v1/portfolio/ranking`, `GET /api/v1/portfolio/ranking.csv`: graduatoria e sua esportazione.
- `PUT /api/v1/portfolio/ranking/{ref}`: sposta una richiesta (la motivazione è richiesta); con `unit` e `period` la posizione è quella nella graduatoria ristretta.
- `PUT /api/v1/portfolio/settings`: impostazioni della graduatoria.
- `GET|POST /api/v1/elements/{ref}/outcome`: piano dei benefici e decisione.
- `GET /api/v1/portfolio/checkpoints`: i riscontri dei benefici da fare per la persona.

Rotte in `internal/api/governance/control_room.go`: `GET /api/v1/portfolio/control-room`, `POST /api/v1/portfolio/scenarios`, `DELETE /api/v1/portfolio/scenarios/{id}`.
Nessun lavoro periodico né aggancio agli eventi del nucleo.

## Permessi

- `element.read`: leggere scorecard e graduatoria.
- `portfolio.admin`: scorecard (bozza, pubblicazione), impostazioni, scenari; sposta ogni richiesta. Di serie lo ha il ruolo «Governo del portafoglio» (`portfolio_manager`); implica `projects.plan`.
- Valutare una richiesta o spostarla: anche chi ha sulla richiesta uno dei ruoli indicati nella definizione della scorecard (`ScorerRoles`) o nelle impostazioni (`RankRoles`).
- Piano dei benefici: lo pianifica `portfolio.admin` o lo sponsor; lo decide lo sponsor.
- `tenant.admin` passa ogni controllo: l'azione è d'ufficio, con motivazione e traccia nel registro (`portfolio.value.decide` registra la decisione d'ufficio; vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna variabile d'ambiente. Le impostazioni della graduatoria stanno in `portfolio_settings` e si cambiano da `PUT /api/v1/portfolio/settings`.

## Prove

- Unitarie: `go test ./internal/modules/portfolio/... ./internal/api/portfolio/...`
- Integrazione: `go test -tags devtools -run '^(TestScorecardAndRanking|TestPortfolioMoveInScopedRanking|TestBudgetRankingFromCeiling)$' ./internal/itest`
- Browser: `web/e2e/demand/ranking.spec.ts`.

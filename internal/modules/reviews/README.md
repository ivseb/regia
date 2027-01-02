# Valutazioni

Il modulo `reviews` gestisce le valutazioni con questionari lungo il ciclo di vita della richiesta e del progetto: team valutatori con scadenze (SLA) ed escalation, tipi di valutazione (per richiesta, impatto, progetto o work package), modelli di questionario versionati con condizioni, precompilazioni e regole di derivazione, storia delle risposte, prescrizioni, disaccordo e proposte dell'AI. La valutazione è un elemento di tipo `review` con il suo processo. Non contiene i contenuti: team, tipi, modelli e processo arrivano dal pacchetto di partenza (`starter/`) e si modificano per organizzazione. I requisiti che ne nascono sono in [`requirements`](../requirements/README.md). Guide: [docs/development/project-assessments.md](../../../docs/development/project-assessments.md).

## Entità e tabelle

- Valutazione (`elements` con `ext_review`): letta e scritta; spazio delle richieste `DEM`.
- Tipi di valutazione e team (`review_types`, `org_units`, `unit_members`, `groups`): letti e scritti dalla configurazione.
- Modelli di questionario e versioni (`questionnaire_templates`): bozza e pubblicata. Risposte (`questionnaire_answers`), assegnazione delle sezioni (`questionnaire_assignments`), proposte dell'AI (`questionnaire_ai_proposals`).
- Prescrizioni (`review_prescriptions`) e proposte di requisiti e cataloghi (`review_requirement_proposals`, `review_catalog_proposals`).
- Bersagli (`ext_impact`, `ext_work_package`, `ext_application`, `ext_requirement`, `scope_impacts`): letti per il dossier e le precompilazioni; allegati alle risposte (`attachments`).
- Processi (`process_definitions`, `process_versions`, `element_types`) e ruoli (`roles`, `role_assignments`): letti.

Le query sono in `internal/reviewsql`. I modelli di partenza sono in `starter/assessments_standard.json`, `starter/assessments_project.json` e `starter/review_standard.json`.

## Flussi principali

- **Aprire e compilare una valutazione:** `internal/api/reviews/routes.go` → `internal/api/reviews/reviews.go` → `review.go`, `questionnaire.go` → `internal/reviewsql`.
- **Decidere, prescrivere, contestare:** `internal/api/reviews/reviews.go` → `review.go` (`permsOf`, `canDecide`), `disagreement.go`, `exits.go` → `internal/reviewsql`.
- **Configurare tipi e modelli:** `internal/api/reviews/reviews.go` (`review-config/...`) → `config.go`, `catalog.go`, `type_name_queries.go` → `internal/reviewsql`.
- **Proposte dell'AI:** `internal/api/reviews/reviews_ai.go` → `ai_proposals.go`, `ai_sources.go`.
- **Scadenze:** `cmd/regia/serve.go` → `sla.go` (`RunSLA`, `CheckSLA`) → `internal/reviewsql`.

## Punti d'ingresso

Rotte in `internal/api/reviews/routes.go`:

- `GET /api/v1/reviews/inbox`; `GET|POST /api/v1/elements/{ref}/reviews`; `GET /api/v1/reviews/{ref}` con `history`.
- Risposte e decisione: `PUT /api/v1/reviews/{ref}/answers`, `PUT .../assignments/{section}`, `POST .../decision`, `POST .../dossier/refresh`, `POST .../revisit/clear`.
- Prescrizioni: `POST .../prescriptions`, `PATCH|DELETE .../prescriptions/{id}`.
- Disaccordo: `POST .../dispute`, `POST .../dispute/decision`.
- AI: `POST .../ai-proposals`, `POST .../ai-proposals/decide`.
- Configurazione (`/api/v1/review-config`): lettura, `export`, `import`, `types` (`POST`, `PATCH {id}`), `template-facts`, `dossier-fields`, `templates/validate`, `templates/{key}` (con `versions/{n}`, `draft`, `publish`).

Aggancio al nucleo (`reviews.go`, `Register`): fatti per i cancelli, azioni delle regole, reazione al cambio dei campi (`eng.OnFieldsChanged`), dell'applicazione (`OnApplicationChanged`) e della variante del processo (`OnVariantChanged`). Lavoro periodico: `RunSLA`, ogni `REGIA_REVIEW_SLA_INTERVAL` (15 minuti), manda solleciti, ritardi ed escalation una volta sola.

## Permessi

- Lettura: `element.read` (anche solo su alcune unità); la configurazione è delegabile per area, tipo o modello (`engine.RequireConfigure`, area «valutazioni»).
- Sulla singola valutazione non ci sono permessi dedicati: contano i ruoli (`perms` in `review.go`): chi l'ha avviata (titolare), il team valutatore (unità), il responsabile e chi ha una sezione assegnata. Con l'impostazione «valutazioni indipendenti» chi ha risposto non decide. Un tipo con `deciders: answers` non lo decide nessuno: si chiude con l'esito calcolato dalle risposte, e passa al team solo se l'esito non si può calcolare (`answers_close.go`).
- `tenant.admin` passa ogni controllo: compila e decide d'ufficio (`engine.ActsAsAdmin`), con motivazione per l'esito e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)). Azioni registrate: `review.*`, `review_type.*`, `questionnaire.*`, `review_config.import`.
- Le proposte dell'AI richiedono la funzione AI «questionari» accesa per l'organizzazione.

## Metriche

`RunSLA` usa `telemetry.Job`: `regia_job_runs_total`, `regia_job_errors_total`, `regia_job_items_total` (solleciti, ritardi ed escalation) e `regia_job_duration_seconds` con l'etichetta del lavoro `review_sla`. Per il resto valgono le metriche HTTP e del database di [docs/observability.md](../../../docs/observability.md).

## Configurazione

- `REGIA_REVIEW_SLA_INTERVAL`: frequenza del controllo (di serie `15m`; zero lo disattiva), in `internal/platform/config/workers.go`; con `REGIA_WORKERS=off` nessun lavoro parte.
- Impostazioni dell'organizzazione: tipi di valutazione, team, SLA, modelli di questionario, soglie di punteggio e regola delle valutazioni indipendenti (`rbac.Governance`).

## Prove

- Unitarie: `go test ./internal/modules/reviews/... ./internal/api/reviews/...`
- Integrazione: `go test -tags devtools -run '^(TestReviews|TestQuestionnaires|TestAIQuestionnaires|TestProjectAssessments|TestAssessmentDisagreement|TestAssessmentOutputs|TestReviewTeamIsUnit)$' ./internal/itest`
- Browser: `web/e2e/demand/assessment-dossier.spec.ts`, `web/e2e/demand/assessment-disagreement.spec.ts`, `web/e2e/demand/project-assessments.spec.ts`.

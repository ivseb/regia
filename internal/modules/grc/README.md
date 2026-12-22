# Conformità (GRC)

L'area gestisce cataloghi normativi con versioni, requisiti, controlli, applicabilità, evidenze (manuali e automatiche), controlli «vivi» calcolati dai fatti della piattaforma, mappature tra norme e lo spazio dell'auditor (incarichi, campioni, richieste di evidenza, rilievi). Non contiene i rischi, i fornitori ICT e gli incidenti (`internal/modules/risk`), i requisiti di progetto (`internal/modules/requirements`), né il motore delle approvazioni. Note di sviluppo: [docs/development/grc.md](../../../docs/development/grc.md), [docs/development/living-controls.md](../../../docs/development/living-controls.md), [docs/development/auditor-space.md](../../../docs/development/auditor-space.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/grc/internal/grcsql/*.sql`.

- Cataloghi → `frameworks`, `framework_versions`, `requirement_catalogs`, `tenant_frameworks`, `requirements`, `requirement_mappings`.
- Applicabilità → `applicability`, regole in `grc_applicability_rules`, impostazioni in `grc_settings`.
- Controllo → elemento di tipo `control` (`elements`, `element_types`) con estensione `ext_control`; collegamenti in `control_requirements`, `grc_requirement_links`, `requirement_verifications`.
- Efficacia → `grc_effectiveness_rules`, `grc_effectiveness_decisions`.
- Evidenza → elemento con estensione `ext_evidence`; collegamento ai controlli in `grc_evidence_controls`.
- Spazio dell'auditor → `grc_audit_engagements`, `grc_audit_scope`, `grc_audit_samples`, `grc_audit_sample_items`, `grc_audit_requests`, `grc_audit_findings`, `grc_audit_reviews`, `grc_audit_comments`.
- Letti per i controlli vivi: `releases`, `release_arrivals`, `release_approvals`, `gate_decisions`, `sboms`, `environments`, `services`, `findings`, `vuln_exceptions`, `ext_application`.

## Flussi principali

- **Importare e pubblicare un catalogo:** `internal/api/grc/grc.go` (`/api/v1/grc/frameworks/…`), `internal/modules/grc/catalog.go`, `catalog_publish.go`, `csv.go`, `starter.go`.
- **Controlli, applicabilità ed evidenze:** `internal/api/grc/grc.go`, `internal/modules/grc/controls.go`, `applicability.go`, `evidence.go`, `evidence_edit.go`.
- **Controlli vivi e proposte:** `internal/api/grc/grc_living.go`, `internal/modules/grc/living.go`, `mappings.go`, `workbench.go` (mappatura assistita).
- **Spazio dell'auditor:** `internal/api/grc/grc_audit.go`, `internal/modules/grc/audit.go`, `audit_home.go`, `audit_work.go`, `auditpack.go`.

## Punti d'ingresso

Rotte in `internal/api/grc/`:

- `grc.go` (`/api/v1/grc/…`): `dashboard`, `library`, `settings`, `export`, `import`, `audit-pack`, `starters/{key}`, `frameworks/{key}` (con `coverage`, `export`, `draft`, `publish`, `status`), `mappings` (anche `.csv`, `import`), `requirements/{id}`, `rules` (anche `preview`), `recompute`, `scopes/{kind}/{target}`, `controls` (con `assessment`, `requirements`, `scopes`), `evidence` (con `automatic`, `validate`, `reject`, `revoke`), `project-requirements/{ref}/links`, `risks/{ref}/controls`.
- `grc_audit.go` (prefisso `/api/v1/grc/audit`): `home`, `engagements` (con `close`, `pack`, `controls/{ref}/review`, `samples`, `requests`, `findings`), `samples/{id}`, `requests/mine`, `requests/{id}/{answer,close}`, `findings/{id}/{plan,close}`; `GET /api/v1/grc/controls/{ref}/audit` e `POST …/audit/comments`.
- `grc_living.go`: `GET /api/v1/grc/proposals`, `POST /api/v1/grc/living/sync`, `…/controls/{ref}/proposal` (con `rule` e `decision`), `/api/v1/grc/mapping/{workbench,suggestions,bulk}`.
- `compliance_manageable.go`: `PATCH /api/v1/grc/evidence/{ref}`, `PATCH /api/v1/grc/audit/{engagements,requests,findings}/{id}` (nello stesso file stanno anche rotte di altre aree).

Lavoro periodico: `RunRecompute` (`provision.go`), avviato da `cmd/regia/serve.go` con `intervals.GRC`: ricalcola l'applicabilità delle regole per ogni organizzazione. Agganci in `Register` (`grc.go`): fatti del controllo e dell'applicazione (`eng.Facts`), date per le automazioni (`eng.DescribeDate`), processo di partenza del controllo (`eng.Starter`), sorgente di scadenze «Rinnovo evidenza» (`registerDeadlines`).

## Permessi

- `grc.read` (`rbac.GRCRead`): cruscotto, cataloghi, controlli ed evidenze in lettura; `grc.admin` (`rbac.GRCAdmin`): cataloghi, controlli, applicabilità, validazione delle evidenze. Di serie: «Compliance officer» (`compliance_officer`) li ha entrambi.
- `grc.audit` (`rbac.GRCAudit`): incarichi, campioni, richieste e rilievi; «Auditor» ha `grc.read` e `grc.audit`.
- `grc.collect` (`rbac.GRCCollect`): evidenze automatiche per i token API; ruolo «Raccolta evidenze» (`evidence_collector`).
- `tenant.admin` ha `*` e passa ogni controllo: quando supera una regola che a un'altra persona direbbe di no, agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Il ricalcolo è misurato con `telemetry.Job(ctx, "grc_applicability")`: serie `regia_job_*` con etichetta `worker="grc_applicability"`. Per il resto valgono le metriche HTTP e del database di `docs/observability.md`.

## Configurazione

- `REGIA_GRC_INTERVAL` (predefinito 1 ora): intervallo del ricalcolo; zero lo disattiva. `REGIA_WORKERS=off` ferma tutti i lavori.
- Impostazioni dell'organizzazione in `grc_settings` (`PUT /api/v1/grc/settings`) e regole di applicabilità ed efficacia.

## Prove

- Unitarie: `go test ./internal/modules/grc/...`
- D'integrazione: `go test -tags devtools -run '^(TestGRCCompliance|TestGRCLiveControls|TestGRCAuditorSpace|TestGRCEntitiesAndNotifications|TestGRCRisks|TestComplianceManageable)$' ./internal/itest`
- Dal browser: `web/e2e/governance/control-mapping.spec.ts`, `web/e2e/governance/compliance-reads.spec.ts`, `web/e2e/governance/auditor-home.spec.ts`.

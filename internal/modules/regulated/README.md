# SDLC regolato

Il modulo `regulated` porta in un'organizzazione il modello di avvio «SDLC regolato»: demand annuale, valutazioni sul progetto, piano documentale per dimensione, change e CAB solo quando servono, sicurezza per classe. I contenuti sono d'esempio e generici (`starter/*.json`): l'organizzazione importa i propri questionari e il proprio catalogo e archivia questi. Non ha tabelle né rotte proprie e non duplica la logica dei moduli: legge i suoi file nei formati che i moduli già importano e chiama i loro servizi. La guida per chi lo adotta è in [docs/regulated-sdlc.md](../../../docs/regulated-sdlc.md).

## Entità e tabelle

Il modello non ha entità proprie. `Apply` crea, se mancano, voci dei moduli (ogni passo è idempotente: ciò che c'è resta com'è e nell'anteprima risulta «già presente»):

- Campi e opzioni (`field_defs`, `options`): dimensione, metodologia, esposizione, classe di sicurezza, giorni e budget di sviluppo; il tipo di intervento rinomina le opzioni di sistema.
- Etichette di criticità (`criticality_labels`), cataloghi dei requisiti (`requirement_catalogs`).
- Tipi di valutazione e questionari (`review_types`, `questionnaire_templates`).
- Modelli di piano (`plan_templates`) e processi (`process_definitions`), con la variante correttiva.
- Politiche di approvazione e organi di governo (`approval_policies`, `governance_bodies`, `org_units`) e cancelli (`gate_policies`).
- Politica delle vulnerabilità (`vuln_policy`), impostazioni dei test e cadenza dei test di sicurezza (`testing_settings`, `sectest_cadence`), classi di deroga (`waiver_classes`).

I contenuti d'esempio sono in `starter/`: `fields.json`, `requirements.json`, `assessments.json`, `plan_models.json`, `document_plan.json`, `project_corrective.json`, `release_gates.json`. Le sole query proprie, di controllo «esiste già», sono in `internal/regulatedsql/setup.sql`.

## Flussi principali

- **Anteprima e applicazione dall'interfaccia:** `internal/api/setup/setup.go` (rotte `/api/v1/setup/models/{key}`) → `internal/api/setup/setup_models.go` (`runModelAs`, `regulatedDeps`) → `regulated.go` (`Apply`).
- **Da riga di comando:** `cmd/regia/tenant.go` (`cmdTenantApplyModel`) → `internal/api/setup/setup_models.go` (`ApplyModelFull`) → `regulated.go`.
- **Un passo del modello:** `regulated.go` (`applyFields`, `applyRequirements`, `applyReviews`, `applyPlans`, `applyProcesses`, `applyDocumentPlan`) o `governance.go` (`applyApprovals`, `applyVulnerabilities`, `applyGates`, `applyTests`, `applyWaiverClasses`, `applyChangeModels`) → servizio del modulo interessato.
- **Campo «dimensione» condiviso con altri modelli:** `size_field.go` (`SizeField`).

## Punti d'ingresso

Nessuna rotta propria. Il modello si applica da `GET /api/v1/setup/models/{key}` (anteprima) e `POST /api/v1/setup/models/{key}` (applica), definite in `internal/api/setup/setup.go`, con `key` = `regulated_sdlc`; da riga di comando con `regia tenant apply-model --slug <organizzazione> --model regulated_sdlc`. Nessun lavoro periodico né aggancio agli eventi del nucleo.

## Permessi

Le rotte di setup richiedono `tenant.admin`. `Apply` agisce con i permessi pieni dell'amministratore che applica il modello (`adminMemberID`), come previsto dal setup. `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)). Il modello non definisce permessi suoi.

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna variabile d'ambiente. Le soglie d'esempio (per esempio il 25% dei giorni di test o il 10% del budget di automazione) sono impostazioni dell'organizzazione modificabili da **Configurazione**.

## Prove

- Unitarie: `go test ./internal/modules/regulated/...`
- Integrazione: `go test -tags devtools -run '^(TestSdlcRegulated|TestSdlcRegulatedBudgetCommittee|TestSdlcRegulatedFixes|TestSdlcRegulatedProjects|TestSdlcRegulatedFixAfterCreation)$' ./internal/itest`
- Browser: `web/e2e/delivery/sdlc-regulated.spec.ts`.

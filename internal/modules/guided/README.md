# Guida alla stesura delle richieste

L'area contiene le query della guida «Scriviamola insieme»: bozze guidate di una richiesta con risposte, modifiche registrate, collaboratori invitati e corrispondenze con il catalogo delle applicazioni. Il pacchetto ha solo accesso ai dati: instradamento, permessi, consenso all'AI e pubblicazione sono in `internal/api/guided`. Non contiene la richiesta di demand (`internal/modules/demand`), il catalogo (`internal/modules/architecture`) né il modello AI (`internal/ai`). Guida: [docs/guided-drafts.md](../../../docs/guided-drafts.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/guided/internal/guidedsql/*.sql` (`drafts.sql`, `matches.sql`).

- Bozza guidata → `guided_drafts` (proprietario, fase, risposte, revisione, richiesta pubblicata, bozza del portale collegata); storia delle modifiche → `guided_edits`.
- Interruttore dell'organizzazione → `guided_settings`; moduli accesi → `tenant_modules`.
- Bozza del portale collegata → `portal_drafts`.
- Corrispondenze con il catalogo (letti) → `elements`, `ext_application`, `ext_capability`, `ext_impact`, `relations`, `relation_types`, `options`, `spaces`, `members`.

## Flussi principali

- **Creare e riprendere una bozza:** `internal/api/guided/guided.go` (`guidedIndex`, `guidedWrite`, `guideRead`), `internal/modules/guided/drafts_queries.go`, `internal/modules/guided/internal/guidedsql/drafts.sql`.
- **Salvare con controllo delle revisioni:** `internal/api/guided/guided.go` (`PATCH /api/v1/demand/guides/{id}`), `internal/modules/guided/drafts_queries.go` (`Edit`, `ReadDraft`).
- **Corrispondenze con il catalogo e suggerimenti:** `internal/api/guided/guided.go` (`guidedSuggest`), `internal/api/guided/guided_context.go`, `internal/modules/guided/context_queries.go` (`Match`).
- **Accendere la guida:** `internal/api/guided/guided.go` (`guidedConfigure`), `internal/modules/guided/drafts_queries.go` (`SetEnabled`, `IsEnabled`).

## Punti d'ingresso

Rotte in `internal/api/guided/guided.go`:

- `GET|POST /api/v1/demand/guides`: elenco delle proprie bozze (e delle bozze a cui si è invitati) e nuova bozza.
- `GET|PATCH|DELETE /api/v1/demand/guides/{id}`: lettura, salvataggio e cancellazione.
- `POST /api/v1/demand/guides/{id}/suggest`: suggerimento con l'AI, solo con il consenso di chi scrive.
- `PUT /api/v1/tenant/guided-drafts`: accende o spegne la guida (solo `tenant.admin` con sessione).

Lavori periodici e agganci agli eventi: nessuno.

## Permessi

- La guida è per le persone con sessione: servono `element.write` o `portal.submit`; i token API sono esclusi (`guidedEnabled`).
- Una bozza la legge e la modifica chi la possiede o è stato invitato; la richiesta collegata si vede solo se si può leggere (`s.Engine.Get`).
- Azione nel registro: `demand.guide`.
- `tenant.admin` ha `*` e passa ogni controllo (`a.Has("*")` in `guideRead`): può aprire ogni bozza, con traccia nel registro; gli interruttori restano all'amministratore con sessione ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

Nessuna variabile d'ambiente. La guida è spenta finché l'organizzazione non la accende (`guided_settings`); il suggerimento con l'AI segue la configurazione AI dell'organizzazione.

## Prove

- Unitarie: `go test ./internal/modules/guided/...`
- D'integrazione: la verifica (`verifyGuided`) è dentro `go test -tags devtools -run '^(TestProjects)$' ./internal/itest`.
- Dal browser: `web/e2e/discovery/guided-draft.spec.ts`

# Modelli di change standard

L'area gestisce i modelli di change standard: una condizione sui fatti del change e della sua applicazione, una finestra di esecuzione, una scadenza e una percentuale di change da rivedere a campione. Chi gestisce i cambiamenti li scrive, il CAB li approva e li revoca. Non contiene il change in sé (`internal/modules/change`) né le sedute e le decisioni dell'organo (`internal/modules/governance`). Note di sviluppo: [docs/development/change-model.md](../../../docs/development/change-model.md); guida: [docs/change-models.md](../../../docs/change-models.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/changemodel/internal/changemodelsql/*.sql` (`definition.sql`, `model.sql`, `provision.sql`).

- Modello → elemento di tipo `change_model` (`elements`, `element_types`, spazio `CAB`) con estensione `ext_change_model` (condizione, finestra, `valid_until`, `sample_rate`, dati della proposta di revoca).
- Approvazione del modello → `approval_policies` («Approvazione del modello standard», passo con l'organo `cab`) e `process_definitions` (processo `change_model_standard`).
- Ordine del giorno del CAB → `meetings`, `meeting_items`.
- Collegamenti: `changes`, `deployments_live`, `environments`, `relation_types` (relazione `caused_by_change`), `element_key_aliases`, `options`, `spaces`, `space_types`.

## Flussi principali

- **Scrivere e approvare un modello:** `internal/api/governance/cab.go` (`createChangeModel`, `updateChangeModel`), `internal/modules/changemodel/service.go` (`Create`, `Update`), `definition.go` (validazione), poi le transizioni generiche degli elementi.
- **Anteprima della condizione:** `internal/api/governance/cab.go` (`previewChangeModel`), `internal/modules/changemodel/definition.go` (`ValidateCondition`, `PreviewCondition`).
- **Verificare un modello su un change:** `internal/modules/changemodel/check.go` (`Check`, `CheckAt`), usato da `internal/modules/change/models_check.go`.
- **Revoca:** `internal/api/governance/cab.go` (`revokeChangeModel`), `internal/modules/changemodel/revoke.go` (`ProposeRevocation`, `OnIncidentLinked`, `RevokeProposal`), `compose.go` (punti dell'ordine del giorno).

## Punti d'ingresso

Rotte in `internal/api/governance/cab.go`:

- `GET|POST /api/v1/change-models`: elenco e creazione.
- `POST /api/v1/change-models/preview`: anteprima della condizione.
- `GET|PATCH /api/v1/change-models/{ref}`: lettura e modifica.
- `POST /api/v1/change-models/{ref}/revocation`: proposta di revoca.

Lavori periodici: nessuno; `ExpireDue` (`service.go`) porta in «Scaduto» i modelli con `valid_until` passata quando si legge l'elenco e si compone l'ordine del giorno del CAB. Agganci in `Register` (`changemodel.go`): `eng.OnTransition(...)` e `gov.OnDecision(governance.PurposeRevoke, s.onRevokeDecision)` per la decisione del CAB sulla revoca.

## Permessi

- `element.write` (`rbac.ElementWrite`): creare, modificare e proporre la revoca; `element.read` per leggere.
- Chi ha proposto un modello non lo approva (separazione dei compiti); approva il CAB in seduta.
- `tenant.admin` ha `*` e passa ogni controllo: quando supera una regola che a un'altra persona direbbe di no, agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

Nessuna. La finestra del modello ha il fuso orario predefinito `Europe/Rome`, modificabile nel modello.

## Prove

- Unitarie: `go test ./internal/modules/changemodel/...`
- D'integrazione: `go test -tags devtools -run '^(TestStandardModelCycleAndCheck|TestAgendaByScope|TestIncidentOnChangeProposesRevocation|TestChangeStandardModelAndCAB|TestChangeModelWindowInGate)$' ./internal/itest`
- Dal browser: `web/e2e/delivery/cab.spec.ts`

# Quattro occhi

Configurazione delegata, quarta ondata: una modifica **sensibile** alla configurazione, preparata da chi ha la delega (o il permesso d'area) ma non amministra l'organizzazione, non entra in vigore da sola. Resta una **proposta** finché un secondo responsabile dello stesso oggetto, o l'amministratore, la approva. Chi l'ha preparata non può approvarla. Guida per l'utente: [Quattro occhi](../four-eyes.md).

## Scelta: tabella propria, non il motore delle approvazioni

Il motore delle approvazioni (`approval_requests`, passi, `Inbox`, `Decide`) fissa gli approvatori all'apertura, per ruoli, organi o persone. Qui gli approvatori sono dinamici («chiunque configuri lo stesso oggetto, tranne chi ha proposto») e cambiano con le deleghe. Forzare il motore avrebbe voluto dire inventare ruoli finti e rileggere le deleghe a ogni passo, quindi la proposta ha una tabella piccola sua (`config_proposals`, migrazione 0168). Il «Da fare» e gli avvisi leggono dalla tabella.

## Modello

`migrations/0000_baseline.sql` (RLS e `tenant_isolation` come le altre):

- `config_proposals`: `sensitive_kind` (la voce del registro), `area`, `kind`, `key` (l'oggetto), `title` (nome dell'oggetto), `payload` (l'input della funzione di salvataggio di sempre), `base` (impronta dell'oggetto alla proposta), `before` (stato di prima), `changes` (le frasi di «Cosa cambia»), `status` (`pending|approved|rejected|withdrawn|superseded`), `proposed_by/at`, `decided_by/at`, `decision_note`. Un indice univoco consente **una sola proposta in attesa** per voce e oggetto: una nuova sostituisce la precedente (`superseded`).
- `config_sensitive_settings`: una riga per organizzazione con l'elenco delle voci sensibili (`kinds`). Senza riga valgono i predefiniti del registro.

## Motore (`internal/engine/config/four_eyes.go`)

`engine.FourEyes` è il registro e il punto unico di decisione; il server ne tiene uno (`Server.fe`).

```go
fe.Register(engine.Sensitive{
    Kind: "gate_policy", Area: engine.AreaDevsecops, ObjectKind: "", Perms: []string{"devsecops.admin"}, Default: true,
    Can:     func(ctx, tx, actor, key) (bool, error) // facoltativo: chi configura l'oggetto
    Applies: func(ctx, tx, key, payload) (bool, error) // facoltativo: sensibile solo per certi contenuti
    Title:   func(ctx, tx, key, payload) string        // nome dell'oggetto
    Current: func(ctx, tx, key) (any, error)           // stato attuale: se cambia, la proposta è superata
    Changes: func(ctx, tx, actor, key, payload) ([]engine.SensitiveChange, error) // «Cosa cambia»
    Apply:   func(ctx, tx, actor, key, payload) (any, error) // la funzione di salvataggio di sempre
})

sub, err := fe.SubmitOrApply(ctx, tx, actor, kind, key, payload)
```

`SubmitOrApply(ctx, tx, actor, kind, key, payload any) (*Submission, error)`:

- voce non sensibile (spenta nell'elenco dell'organizzazione, o `Applies` falso): chiama `Apply` e restituisce `Submission{Applied: true, Value}`;
- `tenant.admin`: applica subito e scrive l'audit `config.change.skipped` con `four_eyes: "skipped"` («senza seconda approvazione»);
- altri: **prova** `Apply` in una transazione annidata (savepoint) e la annulla, così permessi e validazione arrivano subito dalla logica del modulo e nessuna regola è duplicata; poi crea la proposta (audit `config.proposal.create`), avvisa gli approvatori possibili e restituisce `Submission{ProposalID}`.

La proposta non è un errore: una transazione che torna con un errore verrebbe annullata e la proposta andrebbe persa. Per questo `Submission.ProposalID` non vuoto, e la rotta risponde **202** `{proposed: true, proposal_id}`.

Chi approva (`canObject` e `approvers`): `tenant.admin`; il permesso globale dell'area (`Perms`, più quelli del motore come `process.admin`); l'incarico d'area o d'oggetto di `config_assignments` (`CanConfigure`); per le aree senza `config_assignments` (rischi, conformità) un altro con il permesso del modulo. `Can` sostituisce la regola dove la decisione dipende dall'oggetto (gli iter di «Chi approva»). Il proponente non approva (l'amministratore sì).

Decisioni:

- `Approve`: blocca la riga, ricalcola l'impronta con `Current`; se è diversa segna la proposta `superseded` **senza errore** (così la transazione conferma), avvisa il proponente e l'API risponde **409** `four_eyes.stale`. Altrimenti chiama `Apply` con l'attore che approva, segna `approved`, audit `config.proposal.approve` (`four_eyes: "approved"`), avviso al proponente.
- `Reject` (motivazione obbligatoria), `Withdraw` (solo il proponente). Una proposta già decisa dà 409 `four_eyes.closed`.

`FieldChanges(before, after, ignore...)` (`four_eyes_diff.go`) racconta le differenze di due strutture: `field` (campo cambiato), `item_added`, `item_removed`, `item_changed` (elenchi di oggetti con `id`, `key` o `name`). Le politiche di «Chi approva» riusano invece `PreviewPolicy` (codici `policy.<codice>`, tradotti da `pages/whoApproves/model.ts`).

## Voci registrate (`internal/api/configuration/four_eyes_entries.go`)

| Voce (`kind`) | Chiave | Funzione chiamata da `Apply` | Rotta |
|---|---|---|---|
| `approval_policy` | id iter | `SavePolicy` | `PUT /approval-policies/{id}` |
| `approval_stage_policy` | stage | `CreateStagePolicy` | `POST /approval-policies` |
| `risk_acceptance_policy` | — | `risk.UpdatePolicy` | `PUT /risk-config/acceptance-policy` |
| `risk_matrix` | chiave matrice | `risk.SaveMatrix` | `PUT /risk-config/matrices/{key}` |
| `requirement_exception_policy` | — | `requirements.UpdatePolicy` | `PUT /requirement-config/exception-policy` |
| `vuln_exception_policy` | — | `devsecops.UpdateExceptionPolicy` | `PUT /devsecops/vuln/config/exception-policy` |
| `gate_approvers` | — | `SaveApprovers` | `PUT /devsecops/gate/approvers` |
| `gate_policy` / `gate_policy_delete` | ambiente | `SaveGatePolicy` / `DeleteGatePolicy` | `PUT`/`DELETE /devsecops/gate/policies/{env}` |
| `gate_evidence_map` | — | `SaveEvidenceMap` | `PUT /devsecops/gate/evidence-map` |
| `requirement_applicability` | id requisito | `grc.SetRequirementApplicability` | `PUT /grc/requirements/{id}/applicability` |
| `control_applicability` | riferimento controllo | `grc.SetControlScopes` | `PUT /grc/controls/{ref}/scopes` |
| `process_publish` | chiave processo | `PublishWith` | `POST /processes/{ref}/publish` |

Le rotte chiamano `s.submitJSON(w, r, p, kind, key, payload, statusDiPrima)` al posto della funzione di salvataggio: risposta di sempre se applicata, 202 se proposta. `process_publish` è sensibile solo se la bozza ha passi con approvazione (`Applies`); l'impronta è la bozza (id, numero e hash della definizione), quindi una bozza cambiata dopo la proposta la rende superata. Gli errori di pubblicazione con i problemi della bozza passano da `problemsErr`.

**Aggiungere una voce** (per esempio le «azioni pronte»): scrivere `Register` come sopra con la funzione di salvataggio del modulo in `Apply` e una `Current` che dia lo stato da confrontare; la rotta chiama `submitJSON`. Nessun'altra scrittura va duplicata. L'interfaccia aggiunge il nome (`settings.quattroOcchi.kind.<voce>`) e, se serve, le frasi di `changes`.

L'elenco delle voci sensibili lo cambia solo `tenant.admin` (`PUT /config-sensitive`, audit `config.sensitive.update`).

## API

| Rotta | Risposta |
|---|---|
| `GET /api/v1/config-proposals[?status=pending\|all\|…&kind=&key=&mine=1&todo=1]` | `{items}`: le proposte che chi legge può vedere (le sue e quelle del suo perimetro) |
| `GET /api/v1/config-proposals/{id}` | proposta con `changes`, `can_approve`, `can_withdraw`, `stale` |
| `POST /api/v1/config-proposals/{id}/approve` | proposta; 403 se non può; 409 se superata o già decisa |
| `POST /api/v1/config-proposals/{id}/reject` `{note}` | proposta; la motivazione è obbligatoria |
| `POST /api/v1/config-proposals/{id}/withdraw` | proposta; solo chi l'ha preparata |
| `GET /api/v1/config-sensitive` | `{items: [{kind, area, enabled, default}], customized}` |
| `PUT /api/v1/config-sensitive` `{kinds}` | solo `tenant.admin` |

«Da fare» (`internal/api/todo/todo.go`): `counts.config_changes` e `config_proposals`, le proposte che chi legge può approvare. Avvisi (`internal/engine/notify/settings.go`, tipo `config_change`, eventi `proposed`, `approved`, `rejected`, `superseded`, `withdrawn`): la proposta agli approvatori possibili, la decisione a chi ha proposto.

## Interfaccia

`pages/approvals/FourEyes.tsx`: `ModifichePage` (`/settings/proposals`: da approvare, preparate da me, già decise, più l'elenco delle cose sensibili), `ModificaPage` (`/settings/proposals/$id`: «Cosa cambia» con `ChangeList` di `configHub/Draft.tsx`, Approva, Rifiuta con motivazione, Ritira), `ProposteInAttesa` (la riga «C'è una modifica in attesa di approvazione» in `ChiApprova`, `RiskConfig`, `GateConfig`, editor dei processi e requisito normativo). Funzioni pure in `fourEyesModel.ts` (`proposalChanges` usa `diffFields` di `configHub/differences.ts`). `api.ts` (`call`) emette l'evento `regia:proposed` su un 202 con `proposed`, e il guscio mostra l'avviso breve; i salvataggi che usavano la risposta come nuova configurazione controllano `isProposed`.

## Test

- `internal/itest/configuration_four_eyes_test.go` (`go test -tags devtools -run QuattroOcchi ./internal/itest/`): proposta di un responsabile con il valore ancora vecchio, il proponente non approva, un estraneo non vede né decide, «Da fare» e avviso del secondo responsabile, approvazione e valore nuovo, rifiuto con motivazione, ritiro, proposta superata (409), audit «senza seconda approvazione», elenco delle voci sensibili solo da `tenant.admin`, voce non sensibile applicata subito.
- Aggiornati perché ora una modifica sensibile di un non amministratore è una proposta: `approvals_who_approves_test.go`, `approvals_owners_path_test.go`, `configuration_owners_test.go`, `engine_process_test.go`, `engine_versions_in_force_test.go`, `grc_risks_test.go`, `grc_compliance_test.go` e l'e2e `who-approves.spec.ts`.
- `web/test/four-eyes.test.ts`, `web/e2e/governance/four-eyes.spec.ts` (proposta, «Da fare» dell'altro responsabile, approvazione, telefono a 375 px).

## Limiti noti

- «Cosa cambia» per le voci che non hanno un'anteprima propria mostra campi e voci cambiati con i loro nomi tecnici (traduzione dei soli campi più comuni).
- `control_applicability` non ha ancora una schermata: la rotta passa dai quattro occhi, l'interfaccia no.
- Gli avvisi vanno agli approvatori calcolati alla proposta; chi riceve la delega dopo la trova nel «Da fare», non nel campanello.

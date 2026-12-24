# Ritorno alla richiesta

Il modulo `sendback` gestisce il «non fattibile così» del progetto che torna alla richiesta e la chiusura che restituisce il budget non impegnato. Quando una valutazione del progetto dice che così non si può fare, il PM riporta la richiesta al business con esito, motivazione, vincoli e alternative; la richiesta passa nella fase di ritorno (impostazione `return_phase`) mentre il progetto resta dov'è. Il business decide dal portale: prosegue con un'alternativa, chiede una variazione di budget o tempo, oppure chiude (il progetto si annulla e il budget non impegnato torna al padre; la richiesta si chiude solo se non ha altri progetti aperti, altrimenti riprende dalla fase di partenza). Non contiene il processo della richiesta (nucleo `internal/engine` e `demand`), il budget (`finance`) né il progetto (`projects`).

## Entità e tabelle

- Ritorno (`demand_returns`): esito, motivazione, vincoli, alternative e decisione del business. Letto e scritto.
- Impostazione della fase di ritorno (`demand_settings`): letta e scritta.
- Richiesta e progetto (`elements`, `ext_demand`, `project_requests`): letti; il passaggio di fase passa dal motore.
- Valutazioni del progetto (`ext_review`): lette per proporre le alternative.
- Budget: le righe di restituzione (movimenti «return») sono scritte tramite il servizio `finance`; non ci sono query proprie sul budget.
- Persone (`members`): lette.

Le query sono in `internal/sendbacksql` (`returns.sql`, `decisions.sql`).

## Flussi principali

- **Il PM riporta la richiesta al business:** `internal/api/sendback/routes.go` → `internal/api/sendback/sendback.go` (`createReturn`) → `actions.go` (`Create`) → `internal/sendbacksql/returns.sql`.
- **Il business decide dal portale:** `internal/api/sendback/sendback.go` (`requestReturn`, `decideReturn`) → `actions.go` (`ForRequest`, `Decide`) → `internal/sendbacksql/decisions.sql`.
- **Chiudere restituendo il budget:** `internal/api/sendback/sendback.go` (`projectClosePreview`, `closeReturn`) → `actions.go` (`ClosePreview`, `Close`) → servizio `finance`.
- **Impostare la fase di ritorno:** `internal/api/sendback/sendback.go` (`saveDemandSettings`) → `sendback.go` (`GetSettings`, `PutSettings`).

## Punti d'ingresso

Rotte in `internal/api/sendback/sendback.go` (registrate da `routes.go`):

- `GET|PUT /api/v1/demand/settings`: fase di ritorno della richiesta.
- `GET|POST /api/v1/projects/{ref}/return`: stato e creazione del ritorno.
- `GET /api/v1/projects/{ref}/close-preview`, `POST /api/v1/projects/{ref}/close-return`: anteprima e chiusura con restituzione.
- `GET /api/v1/portal/requests/{ref}/return`, `POST /api/v1/portal/requests/{ref}/return/decide`: vista e decisione del business.
- `GET /api/v1/conditions/common-facts`: fatti comuni per le condizioni (delegata a `internal/api/approvals`).

Nessun lavoro periodico né aggancio agli eventi del nucleo.

## Permessi

- Riportare la richiesta (`canReturn`): `projects.plan`, un ruolo con la capacità «plans» sul progetto (di partenza PM e PMO) o `tenant.admin`.
- Chiudere con restituzione (`canClose`): come sopra, oppure `finance.write`.
- Decidere il ritorno (`canDecide`): chi ha aperto la richiesta o ha un ruolo `requester`, `sponsor` o `business_owner`; `tenant.admin` decide d'ufficio.
- Cambiare la fase di ritorno: chi configura i processi (`engine.RequireConfigure`, area processi: `process.admin`, `tenant.admin` o responsabile delegato).
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)). Azioni registrate: `demand.return`, `demand.return.decide`, `demand.settings`, `project.close_return`.

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna variabile d'ambiente. Impostazione dell'organizzazione: la fase di ritorno (`demand_settings`, `return_phase`); per le organizzazioni nuove è «Da ridecidere» nel processo di partenza.

## Prove

- Unitarie: `go test ./internal/modules/sendback/...`
- Integrazione: `go test -tags devtools -run '^(TestReturnToRequest|TestReturnVariationAndRequest|TestCloseAndReturnDirectly)$' ./internal/itest`
- Browser: `web/e2e/demand/request-sendback.spec.ts` e `web/e2e/demand/portal-sendback.spec.ts`.

# Primo giorno nel codice di Regia

Questa guida accompagna chi arriva nuovo con tre percorsi: una richiesta HTTP, un campo nuovo, un passo nuovo in un processo.
Per sfogliare i pacchetti e le firme delle funzioni Go, esegui `make docs` e apri `bin/docs/index.html`.
Le regole di scrittura sono in [AGENTS.md](../AGENTS.md), il quadro d'insieme in [Architettura del codice](architecture.md).

## Che cosa installare

- Go, nella versione di `go.mod` (il toolchain si scarica da solo).
- Node 24 e pnpm, nella versione di `web/package.json`.
- I binari di PostgreSQL 16 o successivo nel `PATH`, oppure nella cartella indicata da `REGIA_PG_BIN`. Il pacchetto usa la 18.
- Per rigenerare le query: sqlc 1.30.0 (vedi il percorso 2).
- Per il linter: `golangci-lint` (il `Makefile` ne indica la versione in `GOLANGCI_VERSION`).

## I primi comandi

Sono i bersagli del `Makefile`; i dettagli sono in [Sviluppo](development.md).

```bash
make web         # compila il frontend dentro internal/webui/dist/app
make build-dev   # bin/regia-dev, con il tag devtools (finti connettori, AI finta)
make seed        # organizzazioni e persone di prova (scripts/dev-seed.sh)
make run         # http://127.0.0.1:8080, dati in ./data
make check       # formattazione, linter, tipi, prove unitarie del web, cataloghi
```

- `make build` produce invece `bin/regia`, il binario di produzione, senza gli strumenti di sviluppo.
- `make check` va lanciato prima di ogni commit. Poi si lanciano **solo le prove mirate** di ciò che hai toccato, una alla volta: la suite completa gira su GitHub a ogni push.
- Una prova Go d'integrazione si lancia così (il tag è obbligatorio): `go test -tags devtools -count=1 -run '^TestDemandVerticalSlice$' ./internal/itest`.
- Una prova unitaria del web: `cd web && node --test test/block.test.ts`.
- Il binario ha anche `regia doctor`, `regia migrate`, `regia backup`, `regia restore`, `regia config`, `regia tenant`, `regia member`, `regia platform-admin`.

## La mappa degli strati

Le dipendenze vanno in un solo senso: `cmd → api → modules → engine → platform`.
La tabella completa, con ciò che ogni strato non contiene, è in `AGENTS.md`.

| Strato | Cartella | In una riga |
| --- | --- | --- |
| Comandi | `cmd/regia` | avvio, sottocomandi, lavori periodici (`serve.go`, `workers.go`) |
| HTTP | `internal/api/<area>` | rotte, decodifica, permessi, risposte |
| Moduli | `internal/modules/<area>` | regole e query di un'area |
| Nucleo | `internal/engine` | elementi, processi, approvazioni, notifiche |
| Piattaforma | `internal/platform` | database, autenticazione, audit, telemetria, i18n, configurazione |
| Web | `web/src` | interfaccia React |

## Dove guardo quando…

| Quando | Guarda |
| --- | --- |
| una rotta risponde 404 o 403 | [contratto delle rotte](architecture.md#contratto-delle-rotte), registrazione in `internal/api/<area>`, poi `internal/api/shared/middleware.go` (`Authed`, `Can`) ed `errors.go` (`InTenant`) |
| non so dove nasce un errore | il campo `code` della risposta `application/problem+json`, poi `grep` del codice in `internal/api/shared/errors.go` e nel modulo |
| un dato di un'altra organizzazione compare (o manca) | `db.InTenant` in `internal/platform/db/db.go` e la politica `tenant_isolation` della tabella |
| devo sapere che cosa è cambiato e chi l'ha fatto | `internal/platform/audit` e la pagina del registro |
| una colonna non esiste | `migrations/`, poi `internal/platform/db/schema` (catalogo, [schema.md](schema.md)) |
| una query è lenta | le metriche `regia_http_request_duration_seconds` e `regia_pool_*`, le tracce ([observability.md](observability.md)) |
| un lavoro periodico non gira | `cmd/regia/serve.go` (chi lo avvia), `REGIA_WORKERS` e la serie `regia_job_runs_total` |
| un testo sbagliato in interfaccia | `web/src/i18n/{it,en}/`, con il glossario `web/src/i18n/GLOSSARIO.md` |
| una condizione di un processo non scatta | `internal/engine/core/condition.go` e i fatti in `internal/engine/facts/process.go` (`ElementFacts`) |
| un passaggio di fase è bloccato | `internal/engine/facts/process.go` (`CheckGates`) e `internal/engine/lifecycle/transitions.go` |
| una firma o un'approvazione | [`internal/engine/approval/decide.go`](../internal/engine/approval/decide.go) e il [percorso di una firma](architecture.md#firmare-un-passo-di-approvazione) |
| una variabile d'ambiente | `internal/platform/config/config.go` e [configuration.md](configuration.md) |
| l'avvio si ferma | `regia doctor`, `cmd/regia/bootstrap.go` (`start`), [operations.md](operations.md) |

## Percorso 1: come attraversa il sistema una richiesta HTTP

Esempio: `POST /api/v1/demand/requests`, la creazione di una richiesta Demand.
[Architettura del codice](architecture.md#una-richiesta-dallinizio-alla-fine) la racconta dal lato del dominio; qui si segue la richiesta anche attraverso la sicurezza, il registro, gli errori e la telemetria.

1. **Instradamento.** `Handler()` in `internal/api/server.go` costruisce il `ServeMux`. Da `registerAreaRoutes` segui `demandhttp.Register(mux, s.State)`. In `internal/api/demand/routes.go` la rotta è questa riga:

   ```go
   mux.HandleFunc("POST /api/v1/demand/requests", shared.InTenant(s.createRequest))
   ```

   Ogni rotta nuova va dichiarata anche in `internal/api/testdata/routes.tsv`: `TestRouteContract` (`internal/api/route_contract_test.go`) confronta l'elenco con il codice. Scrivi il commento del gestore pensando a chi legge la specifica OpenAPI. La prima frase descrive l’operazione.

2. **Middleware.** Alla fine di `Handler()` il `mux` è avvolto così:

   ```go
   app := s.Base(mux, shared.WithReason(profilehttp.WithBrowserLang(
       s.WithPrincipal(s.WithPerimeter(s.WithModules(s.Notify(mux)))))))
   ```

   - `Base` (`internal/api/shared/middleware.go`) assegna l'identificativo della richiesta (`X-Request-Id`), recupera i `panic` e scrive il log; apre anche lo span e conta la richiesta con `telemetry.Request`. Rifiuta le scritture da un'origine diversa (`sameOrigin`).
   - `WithPrincipal` legge il cookie di sessione o il token e crea il `Principal` (persona, organizzazione, permessi). Le sonde `/healthz` e `/readyz` non passano da qui.
   - `WithPerimeter` e `WithModules` (`perimeter.go`, `modules.go`) controllano il perimetro di lettura e che il modulo sia attivo per l'organizzazione.

3. **Controllo della rotta.** `shared.InTenant` (`internal/api/shared/errors.go`) risponde 401 senza sessione e 403 `tenant.required` senza organizzazione attiva. Per un permesso preciso una rotta usa `shared.Can("<permesso>", …)`, che risponde 403 `auth.forbidden` se `p.Can(perm)` è falso.

4. **Decodifica e transazione.** `createRequest` in `internal/api/demand/requests.go`:

   ```go
   var in demand.NewRequest
   if !shared.DecodeJSON(w, r, &in) { return }
   err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
       el, err = s.Demand.Create(r.Context(), tx, shared.ActorOf(r, p), in)
       return err
   })
   ```

   `shared.DecodeJSON` richiede `Content-Type: application/json` (415 altrimenti) e limita il corpo a 1 MiB (`MaxJSONBody`, 413 oltre). `shared.ActorOf` trasforma il `Principal` in un `engine.Actor`, che porta i permessi anche per unità organizzativa.

5. **Organizzazione e sicurezza a livello di riga.** `DB.InTenant` (`internal/platform/db/db.go`) apre una transazione sul pool applicativo e vi imposta, solo per la transazione, `app.tenant_id`, `app.finance`, `app.member_id` e `app.viewer` con `set_config(..., true)`. Il ruolo applicativo non ha `BYPASSRLS`: ogni tabella con `tenant_id` ha la politica creata da `enable_tenant_rls` (definita in `migrations/0000_baseline.sql`):

   ```sql
   create policy tenant_isolation on %s
     using (tenant_id = (select app_tenant()))
     with check (tenant_id = (select app_tenant()))
   ```

   All'avvio `db.CheckApplicationAccess` (`internal/platform/db/access.go`) rifiuta un ruolo applicativo che aggirerebbe queste politiche. Il database è quindi l'ultima difesa, non la prima: i permessi si controllano comunque nel codice.

6. **Permessi nel modulo.** `Service.Create` in `internal/modules/demand/demand.go` chiama prima `checkCreate` (`request_units.go`), che chiede `element.write` (sull'unità, se indicata) oppure `portal.submit`, altrimenti restituisce `engine.ErrForbidden`. Poi valida i dati (`in.Data.validate`) e chiama `s.eng.Create`. Chi amministra l'organizzazione passa i controlli d'ufficio, con motivazione e traccia nel registro (vedi [admin-ex-officio.md](admin-ex-officio.md)).

7. **Query.** Il modulo scrive con le query generate da sqlc, nel pacchetto `internal/modules/demand/internal/requestsql/` (`requests.sql` e i file `.sql.go` accanto). Si usano sempre con la transazione del chiamante:

   ```go
   requestsql.New(tx).CreateData(ctx, el.ID)
   ```

   Nessuna query concatena testo dell'utente: i parametri sono `$1`, `$2`, … (vedi [schema.md](schema.md#query-tipizzate)).

8. **Registro.** Nella stessa transazione `lifecycle.Service.Create` ([`elements.go`](../internal/engine/lifecycle/elements.go)) scrive l'evento con `audit.Append` (`internal/platform/audit/audit.go`):

   ```go
   audit.Append(ctx, tx, audit.Event{
       Action: "element.create", EntityType: t.Key, EntityID: id,
       ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
   })
   ```

   Gli eventi formano una catena per organizzazione, protetta da un blocco consultivo (`internal/platform/audit/internal/auditsql/chain.sql`). Nel payload vanno solo identificativi, mai dati personali in chiaro. Se la funzione restituisce un errore, `pgx.BeginTxFunc` annulla anche l'evento.

9. **Risposta.** Dopo il commit `createRequest` imposta `Location` e risponde `201` con `shared.WriteJSON`. In caso di errore `s.EngineError` (`internal/api/shared/errors.go`) lo traduce: `*engine.ValidationError` → 422 con `code` e `field`, `engine.ErrNotFound` → 404 `element.not_found`, `engine.ErrForbidden` → 403 `auth.forbidden`, e così via.

10. **Errori.** Ogni errore esce come `application/problem+json` da `shared.WriteProblemBody` (`internal/api/shared/problem.go`), con `type`, `title`, `status`, `code`, `detail`, `request_id`. Se la richiesta ha atteso troppo una connessione del pool, `CompleteProblem` lo trasforma in 503 `internal.unavailable`. Il `code` è la chiave che il frontend traduce (cataloghi `errors-*.ts` in `web/src/i18n/`); il `detail` italiano è solo una riserva.

11. **Metriche e tracce.** Quando la richiesta finisce, `Base` chiama `finish(status, durata)` e la serie `regia_http_requests_total` cresce, con le etichette `method`, `route` (il modello, non il percorso) e `status_class`; la durata va in `regia_http_request_duration_seconds`. Il codice è in `internal/platform/telemetry/http.go` e `metrics.go`. Le metriche si leggono su `REGIA_METRICS_ADDR` (solo `127.0.0.1`), le tracce partono con `OTEL_EXPORTER_OTLP_ENDPOINT`; ogni transazione del pool è uno span figlio (`PoolTracer`). Il log `richiesta` contiene `request_id`, `route`, `status`, `duration_ms`, `tenant_id`, `member_id`. Tutto in [observability.md](observability.md).

12. **Provalo.** `TestDemandVerticalSlice` in `internal/itest/demand_test.go` percorre questa strada con un server vero; `TestDemandDataAfterCreation` (`internal/itest/demand_request_data_test.go`) mostra come si controllano codici e stati.

## Percorso 2: come si aggiunge un campo a un elemento

Prima di scrivere codice, scegli il caso.

| Caso | Quando | Che cosa serve |
| --- | --- | --- |
| **Colonna nuova** | il campo fa parte del modello di un modulo (come `desired_date` della richiesta) e il codice lo usa | migrazione, query, DTO, pagina, prove: i passi che seguono |
| **Campo personalizzato** | lo vuole una singola organizzazione e non serve al codice | nessun codice: lo crea chi amministra da Configurazione → Campi |

I campi personalizzati sono gestiti dal nucleo (`internal/engine/fields/fields.go`, `fields_admin.go`, `fields_computed.go`, `fields_view.go`): `CreateField` e `UpdateField` li salvano, `ElementFacts` li offre alle condizioni dei processi, la ricerca li filtra. Le regole d'uso sono in [fields.md](fields.md). Per un campo che deve valere per tutti ci vuole la colonna.

Per la colonna, i passi sono questi. L'esempio è `ext_demand.desired_date`, che puoi seguire in ogni file.

1. **Migrazione.** Cerca l’ultima migrazione con `ls migrations/*.sql | sort | tail -1`. Usa il numero successivo e un nome in inglese. La colonna `desired_date` dell’esempio esiste già in [`0000_baseline.sql`](../migrations/0000_baseline.sql). Per vedere come aggiungere una colonna a una tabella esistente, leggi [`0583_api_token_mfa.sql`](../migrations/0583_api_token_mfa.sql). Una migrazione già distribuita non si modifica mai (`scripts/check-migrations.mjs`, in `make vet`).

   Regole di `AGENTS.md` e di `migrations/README.md`: compatibile con la versione precedente durante il rilascio; per una tabella nuova `tenant_id`, chiave primaria che lo comprende, `select enable_tenant_rls('<tabella>')` e privilegi espliciti a `mytrack_app`; indice per ogni chiave esterna verso tabelle grandi.

2. **Schema generato.** Il catalogo `internal/platform/db/schema/` si rigenera con `make schema` (serve PostgreSQL 16 nel `PATH`) e si controlla con `make schema-check`. Va nello stesso commit della migrazione. Dettagli in [schema.md](schema.md#aggiornare-dopo-una-migrazione).

3. **Query sqlc.** Modifica il file `.sql` del pacchetto (per `desired_date`: `internal/modules/demand/internal/requestsql/requests.sql`, query `UpdateData` e `ViewData`) e rigenera: `PILOT_URL=<database di sviluppo migrato> scripts/generate-queries.sh requestsql`. Serve sqlc 1.30.0. Un parametro che può essere nullo si scrive `sqlc.narg`. Non modificare a mano i `.sql.go`. `scripts/generate-queries.sh --check` verifica che i file generati siano allineati, come in CI. Lo SQL nuovo non va in `internal/api`: `make lint` lo blocca (`scripts/check-api-sql.mjs`).

4. **DTO con tag JSON.** Nel modulo il tipo che attraversa l'API porta il tag. In `internal/modules/demand/demand.go`:

   ```go
   type Data struct {
       // ...
       DesiredDate *string `json:"desired_date,omitempty"`
   ```

   Aggiungi il campo qui, poi in `writeData` (scrittura) e dove `ViewData` costruisce la risposta di lettura. Il nome JSON è in inglese e in `snake_case`. Se serve una regola di validazione, mettila in `Data.validate` e restituisci un errore con codice (`engine.InvalidCode("validation.demand.<nome>", "<campo>", …)`).

5. **Fatti per i processi, se serve.** Un dato che le condizioni devono poter leggere si aggiunge ai fatti del modulo (`s.facts`, registrata con `eng.Facts(TypeKey, s.facts)` in `Register`, e `loadDemandFacts` per l'anteprima) e si descrive per l'editor con `eng.DescribeFacts` nella stessa `Register` (vedi il percorso 3).

6. **Frontend.** Cerca `desired_date` nella risposta in [`elementTypes.ts`](../web/src/api/elementTypes.ts), nei dati di creazione in [`requestTypes.ts`](../web/src/api/requestTypes.ts) e nella modifica in [`demandApi.ts`](../web/src/api/demandApi.ts). Segui poi il modulo di creazione [`NewRequest.tsx`](../web/src/pages/demand/NewRequest.tsx) e in [`DemandData.tsx`](../web/src/pages/demand/DemandData.tsx) per la modifica. Aggiorna il tipo della risposta, `DemandPatch` e [demandChanges](../web/src/pages/demand/demandDataModel.ts), che compone le modifiche. I campi sono in [DemandDataFields](../web/src/pages/demand/DemandDataFields.tsx) e il riepilogo è in [DemandDataSummary](../web/src/pages/demand/DemandDataSummary.tsx). Un dato si modifica dove si legge. Il server decide permessi e stati.

   Raccogli le chiamate in `web/src/api/<area>Api.ts` e usa React Query nella pagina. Importa `call<T>()`, `q()` per i segmenti variabili del percorso e `queryString()` per i parametri da [`web/src/http.ts`](../web/src/http.ts).

7. **Testi in entrambe le lingue.** Ogni testo visibile è una chiave nel catalogo, mai una stringa nel codice. La chiave `work.elementsections.desiredDate` sta in `web/src/i18n/it/work/d.ts` e in `web/src/i18n/en/work/d.ts`. La chiave ha il prefisso dell'area (prima del trattino del nome del file) e si scrive in inglese; usa i termini di `web/src/i18n/GLOSSARIO.md`. Controllo: `cd web && node --test test/i18n.test.ts` e, in `pnpm test`, `scripts/check-i18n.mjs`. I messaggi del server sono in `internal/platform/i18n`.

8. **Prove.**
   - *Unitaria*, accanto al codice (`*_test.go`) o in `web/test/*.test.ts`.
   - *D'integrazione* in `internal/itest`, con tag `devtools`: per un campo della richiesta si estende `TestDemandDataAfterCreation` (`demand_request_data_test.go`) con un `PATCH` e una lettura. Ogni correzione di un difetto porta una prova che senza la correzione fallisce.
   - *Dal browser* in `web/e2e/<area>/` (per esempio `web/e2e/demand/`, `web/e2e/settings/fields.spec.ts` per i campi personalizzati). Si lancia con `make e2e`, di solito solo su GitHub.

9. **Documentazione.** Per una funzionalità nuova scrivi una guida in `docs/development/` e aggiornane l’indice in [development.md](development.md). Se cambia un contratto HTTP, rigenera [OpenAPI](openapi/) con `make openapi`, controlla i cambiamenti nel JSON dell’area e verifica con `make openapi-check`. Il file [`routes.tsv`](../internal/api/testdata/routes.tsv) descrive percorsi e accessi. Gli schemi derivano dal codice Go dei gestori, mentre i tipi in `web/src/api/` vanno aggiornati a mano. Leggi [come si genera OpenAPI](development.md#descrizione-openapi) e la [guida alle API per le integrazioni](api.md).

## Percorso 3: come si aggiunge un passo a un processo

### Come sono fatti i processi

Un processo è un `Workflow` (`internal/engine/core/workflow.go`): fasi, `Transition` fra le fasi, `Gate` (controlli) che devono passare, `Rule` che reagiscono a eventi (`create`, `enter:<fase>`, `exit:<fase>`) con `Action`. Il nucleo lo gestisce in:

- `internal/engine/facts/process.go`: fatti (`ElementFacts`), valutazione dei controlli (`CheckGates`);
- `internal/engine/lifecycle/transitions.go`: i passaggi di fase;
- `internal/engine/core/condition.go`: le condizioni (`Facts` è una mappa `chiave → valori`);
- `internal/engine/process/process_editor.go`, `process_validate.go`, `versions.go`: editor, controlli alla pubblicazione, bozza e versioni;
- `internal/engine/approval/`: politiche di approvazione, passi, firme, deleghe (`policies.go`, `decide.go`, `signatures.go`).

Le versioni pubblicate non cambiano: le richieste già avviate restano sulla versione con cui sono partite, finché non si migrano (`/api/v1/processes/{ref}/migration`). Le rotte dell'editor sono in `internal/api/processes/routes.go`; l'editor web è in `web/src/pages/processes/Processes.tsx` e `web/src/pages/processEditor/`.

### Due modi di aggiungere un passo

| Che cosa | Dove | Codice? |
| --- | --- | --- |
| Una **fase** nuova, un passaggio, una condizione su dati che esistono già, una regola con azioni che esistono già, un passo di approvazione | l'editor dei processi (Configurazione → Processi): si lavora su una **bozza** (`PUT /api/v1/processes/{ref}/draft`), si controlla e si **pubblica** (`POST …/publish`) come nuova versione | no |
| Un **tipo di controllo** (`Check`), un **fatto** (`Facts`) o un'**azione** che nessun modulo offre | codice in `internal/modules/<area>` | sì |

Quando basta l'editor, non scrivere codice: la guida di chi configura è in [guided-processes.md](development/guided-processes.md) e [approvals.md](approvals.md), il modello delle versioni in [development/versions-in-force.md](development/versions-in-force.md).

### Aggiungere al codice un controllo, un fatto o un'azione

Tutto si registra nella funzione `Register` del modulo, che riceve `*engine.Service`. `cmd/regia/serve.go` chiama le `Register` di tutti i moduli all'avvio.

1. **Un controllo in Go.** Un `Gate` può avere una `Condition` (sui fatti) oppure un `Check`: il nome di un controllo registrato con `eng.Guard`. È un `GuardFunc`: restituisce `nil` se il passaggio è permesso, un `*engine.ValidationError` per bloccarlo con un messaggio. Da `internal/modules/demand/demand.go`:

   ```go
   eng.Guard("estimate", func(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
       high, err := requestsql.New(tx).EstimateHigh(ctx, el.ID)
       if err != nil && !errors.Is(err, pgx.ErrNoRows) { return err }
       if high == nil {
           return engine.Required("estimate", "serve una stima di costo prima di questo passaggio")
       }
       return nil
   })
   ```

   Un processo che nomina un `Check` non registrato non si pubblica (`process_validate.go`), e a runtime il controllo risulta «non disponibile» (`CheckGates`). Il controllo gira nella transazione del passaggio: usa solo `tx`, niente chiamate di rete.

2. **Un fatto.** Un fatto è una chiave che le condizioni leggono. Lo aggiungi con `eng.Facts(<tipo>, fn)`, dove `fn` ha la firma `FactsFunc` e scrive con `f.Set("chiave", valori…)`. Si descrive anche per l'editor con `eng.DescribeFacts`, altrimenti le persone non lo vedono nel costruttore delle condizioni. Esempio vero, `registerBudgetFacts` in `internal/modules/demand/budget_facts.go`:

   ```go
   eng.Facts(TypeKey, budgetFacts)
   eng.DescribeFacts(TypeKey, budgetFactInfo...)
   ```

   `FactsModule` e `DescribeFactsModule` fanno lo stesso per tutti i tipi di un modulo, anche quelli creati dopo dall'editor. I fatti si calcolano solo quando servono (`lazyFacts`).

3. **Un'azione di regola.** `eng.Action(kind, fn, check)` registra l'azione (`ActionFunc`); `check` è facoltativo e valida i parametri alla pubblicazione. `eng.DescribeAction` ne dà nome e campi all'editor. Da `internal/modules/reviews/reviews.go`:

   ```go
   eng.Action(ActionOpen, s.actionOpen, s.checkOpen)
   eng.DescribeAction(engine.ActionSchema{Kind: ActionOpen, Name: "Apri una valutazione", /* ... */})
   ```

   Se l'azione non ha niente da fare restituisci `engine.ErrNoEffect`: la regola prosegue senza scrivere nella storia. Le azioni girano nella transazione dell'evento: gli effetti verso l'esterno (posta, webhook) passano dalle code, non da chiamate dirette.

4. **Altri punti di estensione.** `engine.Hooks` (`internal/engine/core/engine.go`) elenca anche `GateItems` (chi sblocca un controllo), `OnFieldsChanged`, `OnVariantChanged`, `AfterTransition`.

5. **Nomi.** I nomi che l'editor mostra (`Name` dei fatti, `Name` e `Description` degli schemi) sono scritti in italiano nel modulo; `i18n.Name` (`internal/platform/i18n/i18n.go`) li traduce con la tabella `namesEn` (`names_en.go`) e, senza voce, restano in italiano: aggiungi la traduzione inglese insieme al nome.

### Come si prova

- Le prove unitarie del nucleo sono accanto al codice, per esempio [`core/condition_test.go`](../internal/engine/core/condition_test.go) e [`process/rule_validate_test.go`](../internal/engine/process/rule_validate_test.go).
- Il comportamento di un processo si prova in `internal/itest`: `TestConfigurableProcess` (`engine_process_test.go`) crea un processo, lo pubblica e fa passare un elemento; `engine_process_editor_test.go` copre l'editor; `projects_stages_gates_test.go` e `devsecops_gate_versions_test.go` i controlli.
- Per una modifica all'editor web, la prova unitaria sta in `web/test/` e quella dal browser in `web/e2e/settings/` o `web/e2e/demand/`.

Se il passo cambia l'esito di un processo già in uso, ricorda che le richieste aperte restano sulla loro versione: la pubblicazione lo dice e propone la migrazione con anteprima.

## Prima del commit

1. `make check`.
2. Le prove mirate di ciò che hai toccato, una alla volta.
3. Commit in italiano, una cosa per commit; un rinomina o uno spostamento sta in un commit a parte.

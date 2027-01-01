# Architettura del codice

Per orientarti, parti dalla [mappa delle aree](#mappa-delle-aree) o cerca il [gestore HTTP](#dove-cercare-un-gestore-http) della rotta. Per seguire una scrittura dalla rotta alla query puoi leggere [come si crea una richiesta Demand](#creare-una-richiesta-demand) o [come si firma un passo di approvazione](#firmare-un-passo-di-approvazione). Le regole di scrittura sono in [AGENTS.md](../AGENTS.md) e gli approfondimenti in [development.md](development.md).

Per avviare il progetto e fare la prima modifica segui la [guida al primo giorno](onboarding.md). Per cercare un tipo o una funzione Go, esegui `make docs` e apri `bin/docs/index.html`.

## In una frase

Regia è un solo binario Go (`cmd/regia`) che contiene il server HTTP, le migrazioni del database e il frontend React già compilato. PostgreSQL isola i dati delle organizzazioni (tenant) con la sicurezza a livello di riga (RLS).

## Cartelle

```
cmd/regia          avvio del server e comandi di amministrazione (tenant, member, backup, …); con il tag devtools anche «dev» e «bench»
cmd/regia-ci       comando per le pipeline dei clienti (solo libreria standard)
internal/api       server HTTP e gestori per area, con servizi e controlli comuni in shared
internal/modules   una cartella per area funzionale con regole e query
internal/engine    nucleo comune: elementi, tipi, processi, transizioni, campi, query, approvazioni, notifiche
internal/ai        fornitori dei modelli, budget, strumenti dell'assistente
internal/platform  infrastruttura: db, auth, rbac, audit, i18n, config, tenant, backup
internal/itest     prove d'integrazione con un PostgreSQL vero (tag devtools)
internal/devtools  finti connettori e fornitore AI finto: solo con il tag devtools
internal/bench     dati sintetici e misure di prestazione: solo con il tag devtools
internal/webui     incorpora il frontend compilato
migrations         schema del database, file SQL numerati
web/src            frontend React + TypeScript
web/e2e            prove dal browser (Playwright), una cartella per area
docs               documentazione per chi usa, amministra e sviluppa
deploy, ci         immagini, unità systemd, involucri per le pipeline dei clienti
scripts            generatori (i18n, contrasto) e dati di prova
```

## Come seguire una chiamata dal browser

Parti dalla pagina in [pages](../web/src/pages/) e segui la funzione usata da React Query. I [client HTTP](../web/src/api/) raccolgono le chiamate per area. [index.ts](../web/src/api/index.ts) riesporta i simboli comuni per mantenere validi gli import esistenti. Aggiungi i nuovi metodi al client dell’area e usa [http.ts](../web/src/http.ts) per codificare i parametri e gestire le risposte.

Per esempio, [BudgetDecision](../web/src/pages/budget/BudgetDecision.tsx) legge i dati del passo con [budgetDecisionApi](../web/src/api/budgetDecisionApi.ts) e [moneyAskApi](../web/src/api/moneyAskApi.ts). Cerca il metodo e il percorso nel [registro delle rotte](../internal/api/testdata/routes.tsv) per trovare il gestore Go e confronta le risposte con [il contratto di finanza](openapi/finance.json).

## Strati e dipendenze

```text
cmd → api → modules → engine → platform
```

La freccia indica la direzione degli import Go. Un pacchetto può usare direttamente uno strato più in basso. Per esempio, un gestore HTTP apre una transazione con `platform/db` e la passa al modulo.

- L’[avvio del server](../cmd/regia/serve.go) e la [costruzione dell’API](../internal/api/server.go) collegano i servizi. I lavori periodici chiamano i servizi anche senza passare da HTTP.
- Lo [strato HTTP](../internal/api) raccoglie rotte, decodifica, controlli di accesso e risposte. Le nuove query vanno nel modulo competente. [Le eccezioni SQL](../scripts/api-sql-allowlist.json) indicano quali gestori interrogano ancora il database direttamente.
- I [moduli](../internal/modules) contengono le regole e le query di ciascuna area. Alcuni pacchetti espongono funzioni, altri costruiscono un servizio con `New` o lo collegano al nucleo con `Register`. Dove presente, `Provision` prepara i dati iniziali dell’organizzazione.
- Il [nucleo](../internal/engine) gestisce elementi, campi, processi, passaggi di fase e ricerca. Comprende [approvazioni](../internal/engine/approval), [notifiche](../internal/engine/notify) e [webhook](../internal/engine/webhooks). I moduli registrano le proprie regole nel nucleo. Per esempio, [`finance.Register`](../internal/modules/finance/finance.go) usa `approval.Service.OnClose` per applicare le decisioni sul budget. Il nucleo può così richiamare la finanza senza importarla.
  La radice `internal/engine` è la facciata di dieci sottopacchetti, dal basso verso l'alto: `core` (vocabolario comune: attore, errori, elemento, definizione del processo, condizioni, punti di estensione), `config` (chi configura e doppia firma), `visibility` (chi vede che cosa, lettura dell'elemento), `fields` (campi personalizzati), `facts` (fatti e cancelli), `element` (storia, collegamenti, etichette), `automation` (regole e avvisi), `process` (processi e versioni), `lifecycle` (creazione, modifica, transizioni) e `search` (linguaggio di ricerca). Chi sta fuori importa solo `regia/internal/engine`: `service.go` riunisce i servizi e `exports.go` riesporta i nomi. L'unico ciclo, fra `automation` e `lifecycle`, si scioglie con l'interfaccia `Upstream`, collegata in `newService()` e provata da `upstream_test.go`.
- La [piattaforma](../internal/platform) fornisce database, identità, permessi, registro, configurazione, traduzioni e osservabilità. Due file importano il nucleo in senso inverso. [`admin/security.go`](../internal/platform/admin/security.go) legge e scrive le capacità dei ruoli con `engine.RoleCaps`. [`tenant/tenant.go`](../internal/platform/tenant/tenant.go) prepara le relazioni di base e i prefissi dei riferimenti con `EnsureBaseRelations` e `EnsureRefPrefixes`.
- L’[assistente](../internal/ai) riceve le chiamate dall’API e usa il nucleo, la piattaforma e i moduli `architecture`, `collab`, `devsecops`, `finance`, `grc`, `knowledge`, `projects`, `reviews`, `risk` e `work`.

## Misurare la struttura

Dalla radice del repository, `go run ./scripts/structure` mostra per ogni pacchetto i file, le righe, le mappe e le chiamate SQL. Con `-json` mostra anche le singole funzioni lunghe, le dipendenze, le esclusioni del linter e i simboli senza commento. Per capire una variazione confronta i risultati sul ramo di partenza e sul ramo di lavoro.

Il [comando di misura](../scripts/structure) analizza la sintassi dei file Go in `cmd`, `internal` e `migrations`, compresi quelli con il tag `devtools`. Le prove contribuiscono solo agli import e alle direttive `nolint`.

| Misura | Criterio e limite |
|---|---|
| Dimensione | Righe fisiche e file per pacchetto. I due massimi fra tutti i pacchetti possono solo diminuire; ne è escluso il catalogo delle tabelle, generato e verificato in CI con `make schema-check`. Ogni file oltre 600 righe ha anche un limite proprio. |
| Funzioni e metodi | Il resoconto conta le dichiarazioni con corpo oltre 80 e 200 righe fisiche, poi applica il criterio di `funlen`. Esclude la prima e l’ultima riga e sottrae i commenti interni, uno per commento anche se è su più righe. Sopra 80 il limite è per singola funzione o metodo. |
| Mappe | Ogni occorrenza sintattica di `map[string]any` nel pacchetto, anche in un tipo o in un valore letterale. |
| SQL testuale | Ogni chiamata che passa il testo al driver, anche se la query arriva da una variabile. Per i lotti conta `Queue`, una volta per chiamata. Il [riconoscimento](../scripts/structure/sql.go) usa il nome del metodo, gli argomenti e, per i casi ambigui, le dichiarazioni locali. Può non riconoscere chiamate indirette o tipi dichiarati altrove. I pacchetti [generati da sqlc](schema.md#query-tipizzate) sono verificati in CI e contati separatamente. Per il codice manuale il confronto con Git rileva anche una sostituzione a totale invariato, confrontando nel pacchetto il metodo e l’espressione passata al driver. Se si passa una variabile vede il nome e non il testo calcolato. Il [controllo specifico HTTP](../scripts/check-api-sql.mjs) copre anche operazioni senza testo SQL. |
| Dipendenze | Una coppia per area di origine e destinazione, più il numero di import per coppia di pacchetti in aree diverse. Gli import verso uno strato superiore sono vincolati al file. |
| Esclusioni | Numero di direttive `nolint` per file e per linter. |
| Documentazione | Ogni funzione, metodo, tipo, variabile o costante esportati senza un commento di documentazione. Conta anche il commento di un gruppo di dichiarazioni. |

Il controllo ordinario di lunghezza e complessità in `make lint` usa le differenze da `LINT_BASE`. Perciò le funzioni preesistenti fuori soglia possono superarlo. Il [registro dei massimi](../scripts/structure/limits.json) copre anche il codice invariato. Se una misura scende, esegui `go run ./scripts/structure -update` e includi il registro nella modifica. Il comando rifiuta gli aumenti. Sia `make check` sia la CI confrontano il registro anche con quello del riferimento Git, così alzare un limite a mano non basta per superare la verifica.

[Depguard](../.golangci.yml) verifica gli strati sull’intero albero e indica il motivo di ogni dipendenza fra moduli ammessa. L’autorizzazione vale per il pacchetto sorgente indicato e per la destinazione precisa. Per creare i primi sottopacchetti comunicanti di un modulo occorre dichiarare nella sua regola il prefisso del modulo stesso. Le nuove cartelle senza regola non possono importare pacchetti di `internal/modules`.

## Mappa delle aree

Ogni riga corrisponde a una cartella di `internal/modules`. Il `README.md` di ciascuna area ne descrive le responsabilità e i punti di ingresso. Per seguire una funzione parti dalla seconda colonna. Per capire che cosa può cambiare se modifichi un pacchetto, cercane il nome nella terza colonna delle altre righe.

La mappa comprende **46 aree e 60 dipendenze dirette** tra aree. Ogni sottopacchetto conta per la propria area. Per esempio, un import di un connettore da parte di `testmgmt` compare come dipendenza da `devsecops`. Più import fra le stesse due aree contano una volta. Il trattino indica che il codice di produzione non importa altre aree. Restano fuori dal conteggio il nucleo, la piattaforma, le prove e i collegamenti tramite funzioni registrate o tabelle condivise.

Le aree del codice e i moduli attivabili in un’organizzazione hanno scopi diversi. Per sapere quale opzione abilita una rotta consulta il [contratto delle rotte](#contratto-delle-rotte). Per esempio, il contratto assegna le decisioni di approvazione a `core`. Il servizio si trova in `engine/approval`.

### Demand e portafoglio

| Area | Responsabilità | Altre aree importate |
| --- | --- | --- |
| [`discovery`](../internal/modules/discovery) | Evidenze, proposte e stime che precedono una richiesta | — |
| [`guided`](../internal/modules/guided) | Bozze, collaboratori e suggerimenti per la stesura di una richiesta | — |
| [`demand`](../internal/modules/demand) | Richieste, stime, sponsor e campagne di raccolta | `governance`, `portfolio` |
| [`reviews`](../internal/modules/reviews) | Valutazioni, team valutatori, questionari e tempi di risposta | — |
| [`portfolio`](../internal/modules/portfolio) | Schede di valutazione, graduatoria e scenari di portafoglio | — |
| [`governance`](../internal/modules/governance) | Organi, sedute, decisioni e verbali | — |
| [`planning`](../internal/modules/planning) | Piano delle richieste, dipendenze, roadmap e carico dei team | — |
| [`report`](../internal/modules/report) | Rapporti di avanzamento, indicatori e cruscotto di portafoglio | `demand`, `finance`, `planning` |
| [`todo`](../internal/modules/todo) | Attività personali, richieste ferme e decisioni in attesa | `demand`, `report` |

### Progetti, lavoro e documenti

| Area | Responsabilità | Altre aree importate |
| --- | --- | --- |
| [`programs`](../internal/modules/programs) | Programmi, unità coinvolte e incarichi | — |
| [`projects`](../internal/modules/projects) | Progetti, fasi, piano di lavoro e modifiche al piano approvato | `devsecops`, `finance`, `planning`, `work` |
| [`docplan`](../internal/modules/docplan) | Documenti richiesti in ogni fase del progetto, autori e approvazioni | `knowledge`, `projects` |
| [`work`](../internal/modules/work) | Spazi di lavoro, Epic, Story, lavagne e sprint | — |
| [`testmgmt`](../internal/modules/testmgmt) | Casi e cicli di test, collaudo, riserve e importazione da ALM | `deadlines`, `devsecops` |
| [`finance`](../internal/modules/finance) | Budget dell’anno e delle aree, costi e chiusura dei periodi | `work` |
| [`sendback`](../internal/modules/sendback) | Rinvio del progetto alla richiesta, soldi e giorni in più, chiusura e restituzione del budget residuo | `finance`, `projects` |
| [`collab`](../internal/modules/collab) | Commenti, menzioni, allegati e osservatori sugli elementi | — |
| [`knowledge`](../internal/modules/knowledge) | Pagine, versioni, documenti controllati e revisioni periodiche | `collab` |
| [`views`](../internal/modules/views) | Viste salvate e condivise degli elenchi | — |

### Applicazioni, modifiche e sicurezza

| Area | Responsabilità | Altre aree importate |
| --- | --- | --- |
| [`architecture`](../internal/modules/architecture) | Catalogo di applicazioni, dipendenze e analisi d’impatto | — |
| [`externals`](../internal/modules/externals) | Servizi usati e non nostri: dati visti, responsabile, accordo e applicazioni che li usano | — |
| [`change`](../internal/modules/change) | Change di esercizio, piano, autorizzazione e riesame | `changemodel`, `devsecops`, `governance` |
| [`changemodel`](../internal/modules/changemodel) | Catalogo e approvazione dei modelli di change standard | `governance` |
| [`devsecops`](../internal/modules/devsecops) | Connettori, pipeline, vulnerabilità, gate di rilascio e rilasci | `architecture`, `deadlines`, `grc`, `requirements` |
| [`sectest`](../internal/modules/sectest) | Verifiche di sicurezza, rilievi e riverifiche | `deadlines`, `devsecops`, `requirements` |
| [`requirements`](../internal/modules/requirements) | Requisiti, prescrizioni, evidenze, verifiche e deroghe | `deadlines`, `reviews` |
| [`problems`](../internal/modules/problems) | Creazione e collegamento del lavoro di rimedio del team | `work` |
| [`deadlines`](../internal/modules/deadlines) | Classi e coda comune delle scadenze di deroghe e rimedi | — |

### Rischi e conformità

| Area | Responsabilità | Altre aree importate |
| --- | --- | --- |
| [`risk`](../internal/modules/risk) | Rischi, fornitori ICT, contratti, incidenti e notifiche normative | `changemodel`, `deadlines`, `privacy` |
| [`privacy`](../internal/modules/privacy) | Trattamenti, flussi di dati, valutazioni d’impatto e violazioni | `architecture` |
| [`grc`](../internal/modules/grc) | Cataloghi normativi, controlli, applicabilità, evidenze e audit | `deadlines` |
| [`continuity`](../internal/modules/continuity) | Continuità operativa, analisi degli impatti e prove di resilienza | `grc`, `problems` |
| [`suppliers`](../internal/modules/suppliers) | Fornitori delegati, affidamenti di applicazioni e perimetro di lavoro | — |

### Persone e organizzazione

| Area | Responsabilità | Altre aree importate |
| --- | --- | --- |
| [`assignments`](../internal/modules/assignments) | Assegnazione e revoca degli incarichi sulle unità | — |
| [`access`](../internal/modules/access) | Revisione degli accessi, campagne e scadenze | `grc`, `identityrules` |
| [`emergency`](../internal/modules/emergency) | Attivazione e riesame degli accessi di emergenza | — |
| [`identityrules`](../internal/modules/identityrules) | Regole che associano i gruppi del fornitore di identità ai ruoli | — |
| [`responsibilities`](../internal/modules/responsibilities) | Regole di governo, copertura degli incarichi e riesami | — |
| [`reorg`](../internal/modules/reorg) | Riorganizzazioni, impatto sugli accessi e applicazione alla data prevista | — |
| [`handover`](../internal/modules/handover) | Passaggio di consegne prima di sospendere una persona | — |

### Avvio, configurazione e importazione

| Area | Responsabilità | Altre aree importate |
| --- | --- | --- |
| [`setup`](../internal/modules/setup) | Guida alla configurazione iniziale e modelli applicati | — |
| [`processmap`](../internal/modules/processmap) | Mappa dei processi pubblicati, delle valutazioni e delle approvazioni | — |
| [`demandproject`](../internal/modules/demandproject) | Modello di avvio «Dal demand al progetto» | `demand`, `docplan`, `projects`, `regulated`, `reviews` |
| [`regulated`](../internal/modules/regulated) | Modello di avvio «SDLC regolato» | `changemodel`, `deadlines`, `devsecops`, `docplan`, `projects`, `requirements`, `reviews`, `sectest`, `testmgmt` |
| [`sandbox`](../internal/modules/sandbox) | Ambiente di prova, confronto e promozione della configurazione | — |
| [`importer`](../internal/modules/importer) | Analisi, importazione e annullamento di dati da CSV, Jira e YouTrack | `architecture`, `collab`, `finance`, `work` |

## Dove cercare un gestore HTTP

Se conosci il metodo e il percorso, cerca la rotta in [testdata/routes.tsv](../internal/api/testdata/routes.tsv), poi cerca il percorso sotto `internal/api/`. Di solito la registrazione è in `<area>/routes.go`. Per esempio, [Demand](../internal/api/demand/routes.go) registra direttamente la creazione delle richieste. Per le rotte raggruppate sotto un prefisso segui la funzione chiamata da `Register`, come `s.involveRoutes(mux)`. Cerca il metodo del gestore nello stesso pacchetto HTTP. Il tipo dei dati in ingresso può appartenere al modulo di dominio.

| Cosa vuoi trovare | Dove guardare |
| --- | --- |
| Avvio e instradamento | [`api/server.go`](../internal/api/server.go) costruisce i servizi con `New`. Da `Server.Handler` segui `registerAreaRoutes` per trovare le chiamate a `Register` delle aree. In `Handler` trovi anche le sonde, il flusso di eventi e la composizione dei middleware. [SCIM](../internal/api/scim/scim.go) usa un mux separato e il token dell’organizzazione. |
| Servizi e cache | [`shared.State`](../internal/api/shared/state.go) contiene i servizi e le cache dell’istanza. I server delle aree incorporano lo stesso puntatore, come in [`demand/handler.go`](../internal/api/demand/handler.go). Per trovare il servizio dietro `s.Demand.Create`, segui il tipo del campo `Demand`. |
| Accesso e visibilità | [`shared/middleware.go`](../internal/api/shared/middleware.go) identifica la persona e controlla i permessi. [`shared/perimeter.go`](../internal/api/shared/perimeter.go) limita l’accesso dei fornitori. [`shared/modules.go`](../internal/api/shared/modules.go) associa il percorso al modulo attivabile e verifica se è disponibile. |
| Corpo e risposta | [`shared/problem.go`](../internal/api/shared/problem.go) contiene `DecodeJSON`, `WriteJSON` e `WriteProblem`. [`shared/errors.go`](../internal/api/shared/errors.go) traduce gli errori del dominio in risposte HTTP. |

## Una richiesta, dall'inizio alla fine

1. Sulle rotte dell’applicazione, `WithPrincipal` identifica chi opera. `WithPerimeter` e `WithModules` verificano il perimetro di accesso e i moduli attivi. Il controllo associato alla rotta, come `shared.InTenant` o `shared.Can`, verifica i requisiti specifici prima di eseguire il gestore.
2. Il gestore decodifica il corpo JSON con `shared.DecodeJSON` e apre la transazione tramite [`shared.TenantJSON`](../internal/api/shared/transaction.go) o direttamente con [`DB.InTenant`](../internal/platform/db/db.go). Sulla connessione del ruolo applicativo, `app.tenant_id` delimita l’organizzazione. `app.viewer` identifica la persona per la visibilità dei dati riservati. `app.member_id` e `app.finance` seguono le opzioni della transazione.
3. Il modulo o il nucleo riceve la transazione `tx` e controlla i diritti sull’oggetto. Modifiche e scritture nel registro usano la stessa transazione. Un errore restituito alla funzione che la gestisce annulla le scritture.
4. Dopo il commit il gestore invia la risposta. In caso di errore di dominio `s.EngineError` sceglie stato HTTP e codice per il client.

### Creare una richiesta Demand

`POST /api/v1/demand/requests` crea la richiesta e restituisce l’elemento. Per seguire il salvataggio dei dati della domanda apri questi cinque file.

1. [`api/demand/routes.go`](../internal/api/demand/routes.go) registra `shared.InTenant(s.createRequest)`. Il controllo richiede un’identità autenticata con un’organizzazione attiva.
2. [`api/demand/requests.go`](../internal/api/demand/requests.go) contiene `createRequest`. Il gestore decodifica `demand.NewRequest`, apre la transazione con `s.DB.InTenant` e passa a `s.Demand.Create` i dati della richiesta insieme all’identità e ai permessi ricavati con `shared.ActorOf`.
3. [`modules/demand/demand.go`](../internal/modules/demand/demand.go) contiene `Service.Create`. Segui `checkCreate`, la validazione di `Data` e la chiamata a `s.eng.Create` con `DeferStart: true`.
4. [`modules/demand/request_units.go`](../internal/modules/demand/request_units.go) spiega il primo controllo. Con `unit_id`, `checkCreate` verifica `element.write` sull’unità e interroga `org_units` per controllare che sia una società, una divisione o un reparto attivo. Senza unità richiede `element.write` sull’organizzazione oppure `portal.submit`.
5. [`modules/demand/internal/requestsql/requests.sql`](../internal/modules/demand/internal/requestsql/requests.sql) contiene `AssignUnit`, `CreateData` e `UpdateData`. Sono le tre query chiamate dopo che il nucleo ha assegnato il numero e salvato i campi comuni. Le funzioni Go corrispondenti sono generate da sqlc.

Torna a `demand.go`. Il modulo crea l’elemento con l’unità responsabile (quella indicata o quella che chiede), inserisce la riga in `ext_demand` e completa i dati con `writeData`. Dopo aver assegnato i ruoli chiama `StartProcess`, così le regole iniziali vedono già i dati della richiesta. In `createRequest` la risposta è `201 Created` con `Location` e l’elemento. La prova d’integrazione è `TestDemandVerticalSlice`.

### Firmare un passo di approvazione

`POST /api/v1/approvals/steps/{id}/decision` riceve l’identificativo del **passo**. Per vedere quando la firma lascia aperto il passo, segui la decisione `approved` di un titolare di ruolo in modalità «Devono firmare tutti».

1. [`api/approvals/routes.go`](../internal/api/approvals/routes.go) collega la rotta a `shared.InTenant(s.decide)`.
2. [`api/approvals/decisions.go`](../internal/api/approvals/decisions.go) raccoglie in `decide` la decisione, il commento e le condizioni. Dentro `s.DB.InTenant` passa a `s.Approvals.Decide` la persona ricavata con `shared.ActorOf`, l’identificativo del passo da `r.PathValue("id")` e i dati in `approval.DecideInput`.
3. [`platform/db/db.go`](../internal/platform/db/db.go) apre in `DB.InTenant` la transazione sul pool applicativo. Per le scritture chiama `verifyWrite` prima di eseguire il codice del gestore.
4. [`engine/approval/decide.go`](../internal/engine/approval/decide.go) contiene `Service.Decide`. In `lockPendingStep`, la query `LockStepForDecision` su `approval_steps` e `approval_requests` blocca entrambe le righe con `for update of st, rq`. Il servizio verifica che richiesta e passo siano ancora in attesa e che sia il turno di quel passo. Per la decisione individuale, `mayDecideWhy` controlla chi può firmare, comprese deleghe ed esclusioni.
5. [`engine/approval/signatures.go`](../internal/engine/approval/signatures.go) contiene `sign`. Controlla se la persona ha già firmato, anche per delega, registra la firma in `approval_step_signatures` e conta quelle mancanti con `signersLeft`.

Se mancano firme, `Decide` lascia il passo in attesa. Dopo l’ultima firma `persistDecision` registra la decisione con `RecordDecision`. Trovi entrambe le query in [`decision.sql`](../internal/engine/approval/internal/approvalsql/decision.sql). Il gestore risponde `204 No Content` in entrambi i casi. La prova `TestApprovalAllOrOne` verifica la differenza tra una firma registrata e un passo completato.

### Contratto delle rotte

Ogni registrazione in `internal/api` compare in [testdata/routes.tsv](../internal/api/testdata/routes.tsv) con il modello della rotta, il modulo, il controllo d'accesso e il perimetro di lettura. [`TestRouteContract`](../internal/api/route_contract_test.go) confronta l’elenco con le chiamate a `Handle` e `HandleFunc` in tutti i sottopacchetti HTTP, incluse quelle nei cicli. Aggiungi la dichiarazione insieme al gestore. La prova segnala anche le righe obsolete.

- `core` indica le funzioni sempre disponibili. Le altre chiavi corrispondono ai moduli che l'organizzazione può attivare.
- La terza colonna indica la funzione che protegge la rotta, compreso l'eventuale permesso. Per esempio, `inTenant` corrisponde a `shared.InTenant`. Gli alias locali `pa`, `h` e `read` usano lo stesso controllo, `ad` richiede l'amministrazione dell'organizzazione, `fr` la lettura finanziaria e `push` la scrittura DevSecOps anche su unità.
- `tenant-actor` limita la lettura all'organizzazione e al perimetro della persona. Il modulo verifica le unità, gli incarichi e la riservatezza dell'oggetto. `tenant-internal` esclude gli utenti limitati al portale. `supplier` copre anche la pagina iniziale del portale dei fornitori. Le rotte di accesso dichiarano separatamente credenziali, codice di prima configurazione, secondo fattore, link monouso e stato OIDC. I due gestori di percorsi sconosciuti non leggono dati (`none`).

Per esaminare i parametri, il corpo e le risposte HTTP, apri la [descrizione OpenAPI](openapi/) dell’area. Il generatore legge i gestori e usa la prima frase del loro commento come sommario. Dopo una modifica rigenera i file con `make openapi` e controlla che siano allineati con `make openapi-check`. Verifica anche le risposte effettive con una prova mirata, in particolare quando lo schema è aperto. Vedi [come si genera la specifica](development.md#descrizione-openapi) e la [guida alle API per le integrazioni](api.md).

Le sonde `/healthz` e `/readyz` ignorano le credenziali. Sulle rotte con autenticazione di Regia, quando la richiesta contiene `Authorization`, il server ignora il cookie e rifiuta credenziali assenti, non valide o ripetute. Prima del corpo risolve il membro, i ruoli e i limiti del token. Le transazioni di scrittura dell'organizzazione verificano nuovamente la credenziale e i permessi sulla stessa connessione della modifica. Un diritto perso interrompe la richiesta, un diritto acquisito sarà disponibile dalla richiesta successiva.

### JSON, modifiche parziali ed errori

`internal/platform/strictjson` accetta un solo valore JSON. Le strutture tipizzate rifiutano i campi sconosciuti, anche negli oggetti annidati. I dizionari con chiavi di dominio, come i campi personalizzati, passano alla validazione del modulo.

Nei PATCH il gestore usa [`shared.PatchField(r, nome)`](../internal/api/shared/patch.go) per distinguere una chiave assente (`shared.PatchAbsent`), un valore nullo (`shared.PatchNull`) e un valore esplicito (`shared.PatchValue`), inclusi `0`, `false` e `""`. Il decodificatore rifiuta chiavi ripetute al primo livello. Il significato della cancellazione dipende dal campo.

| Modifica | Assente | Nullo | Valore esplicito |
| --- | --- | --- | --- |
| `PATCH /api/v1/elements/{id}`, `title` | Mantiene il titolo | Rifiuta con 422 | Valida il titolo, anche se vuoto |
| Stessa rotta, `body_text` | Mantiene il testo | Svuota il testo | Scrive il testo indicato |
| `PATCH /api/v1/demand/requests/{id}`, `estimate_low_cents`, `estimate_high_cents`, `estimate_effort_days` | Mantiene la stima | Applica i controlli di cancellazione della singola stima | Scrive anche lo zero |

Per le stime resta disponibile `clear`. Specificare insieme il campo e il suo nome in `clear` restituisce 422. I vincoli di fase valgono anche per `null`. Gli altri campi conservano le convenzioni del proprio modulo.

Gli errori HTTP di Regia usano `application/problem+json`. Oltre a `status`, `title` e `code`, possono includere `field`, `params` e i dettagli di dominio necessari al client. Per esempio, un gate bloccato conserva la decisione nel corpo del 409. `TestHandlerErrorFormats` impedisce risposte d'errore scritte direttamente nei gestori.

I protocolli OAuth, SCIM e MCP mantengono i rispettivi formati interoperabili. In particolare la registrazione dinamica OAuth accetta le estensioni dei client, SCIM usa `application/scim+json` e MCP gestisce i messaggi JSON-RPC. I webhook dei fornitori ricevono il payload originale, sul quale si verifica la firma.

## Database

- Il motore delle migrazioni (`internal/platform/db/migrate.go`) applica in ordine i file di `migrations/` all'avvio, sotto un lock, e verifica che i file già applicati non siano cambiati (SHA-256).
- Ogni tabella di un'organizzazione ha `tenant_id` e chiama `enable_tenant_rls`. L'applicazione si collega con un ruolo soggetto alla RLS; le migrazioni con il proprietario dello schema.
- La riservatezza delle singole richieste (`conf_viewer_ok`) si aggiunge alla RLS.

## Frontend

- `web/src/router.tsx` definisce le pagine (TanStack Router); le pagine stanno in `web/src/pages/<area>/`, i pezzi di interfaccia comuni in `web/src/components/`, le funzioni generiche in `web/src/lib/`. Nella radice restano l'ossatura (avvio, router, guscio, sessione) e i fogli di stile.
- Le chiamate al server passano da `call<T>()` di `web/src/http.ts`; ogni area ha il suo `web/src/api/<area>Api.ts` con i tipi delle risposte. Lo stato del server si legge con react-query.
- I testi stanno in `web/src/i18n/{it,en}/<area>.ts`; `scripts/gen-i18n.mjs` genera i pacchetti caricati a richiesta. Le chiavi, in inglese, iniziano con il prefisso del file (la parte del nome prima del trattino).

## Come si aggiunge…

**Un endpoint.** Parti da `internal/api/<area>/routes.go`, registra la rotta con il controllo di accesso e aggiorna il [contratto delle rotte](#contratto-delle-rotte). Metti il gestore nel pacchetto HTTP dell’area, la logica e le query nel modulo, la prova d’integrazione in `internal/itest` e il tipo e la chiamata nel file `<area>Api.ts` del web.

**Una tabella o una colonna.** Nuova migrazione `migrations/NNNN_<what>.sql` (numero successivo all'ultimo, nome in inglese) con `tenant_id`, chiave primaria `(tenant_id, id)`, `enable_tenant_rls` e gli indici sulle chiavi esterne.

**Un modulo.** Crea il pacchetto `internal/modules/<area>` con `Register` e, se serve, `Provision`. Se il modulo è attivabile, aggiungilo a `ModuleDefs` in [`api/shared/modules.go`](../internal/api/shared/modules.go) e allinea `web/src/modules.ts`. Registra le rotte dell’area da `Server.Handler`, i permessi in `internal/platform/rbac`, la pagina in `web/src/pages/<area>` e il documento in `docs/development/`.

**Una pagina.** Componente in `web/src/pages/<area>/`, rotta in `web/src/router.tsx`, testi in `web/src/i18n/{it,en}/<area>.ts`, prova in `web/e2e/<area>/`.

## Prove

| Tipo | Dove | Come si lanciano |
|---|---|---|
| Unitarie Go | accanto al codice | `go test ./internal/<pacchetto>` |
| Integrazione | `internal/itest` | `go test -tags devtools -run TestNome ./internal/itest` (avvia un PostgreSQL incorporato; il tag `devtools` è obbligatorio) |
| Unitarie web | `web/test` | `cd web && node --test test/<file>.test.ts` |
| Browser | `web/e2e/<area>` | `make web build-dev && cd web && E2E_BIN=bin/regia-dev pnpm exec playwright test e2e/<area>/<file>` |

La suite completa gira su GitHub a ogni push su `main` (workflow `ci` ed `e2e`); se entrambi sono verdi, il workflow `deploy` installa l'istanza di prova e la demo.

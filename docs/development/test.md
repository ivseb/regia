# Test e benchmark

## Test
`make test` esegue unit test e test di integrazione, più `pnpm test` del frontend, sempre con `-tags devtools`: le prove usano i finti connettori e il fornitore AI finto di `internal/devtools`, che esistono solo con quel tag (vedi «Strumenti di sviluppo» sotto). Tutto `internal/itest` ha il tag: senza, il pacchetto è vuoto e `go test ./internal/itest` non esegue nulla. I test di integrazione avviano un Postgres incluso in una cartella temporanea e verificano isolamento tra tenant, RLS su tutte le tabelle, riservatezza dei dati finanziari, catena di audit, login, flusso HTTP, backup e ripristino.
- **Senza binari di Postgres** i test di integrazione vengono saltati.
- **In CI** `REGIA_ITEST_REQUIRE_PG=18` fa fallire la suite se Postgres manca o è più vecchio della 18.
- **Tempi.** In locale `make test` esegue i test di integrazione (`internal/itest`) senza `-race`. Con il controllo delle corse sono circa 7 volte più lenti: su un Mac carico si passa da circa 20 a circa 3 minuti. Gli altri pacchetti restano con `-race`. `make test-race` esegue tutto con `-race`, come il giro notturno della CI, che resta la rete di sicurezza per le corse.
- **Postgres dei test senza fsync.** I test di integrazione e l'e2e avviano Postgres con `REGIA_PG_TEST_NOFSYNC=1`, cioè senza scritture sincrone su disco: guadagnano circa il 25%. La variabile non va mai impostata su un'istanza con dati veri, perché un arresto improvviso può corrompere il database.

`make ci` esegue in locale gli stessi passi della CI, tranne l'immagine Docker:
- frontend;
- formattazione e linter;
- vet (con e senza il tag `devtools`), tipi e contrasti;
- test con `-race` (`make test-race`);
- build;
- licenze Go e npm.

## Strumenti di sviluppo (tag `devtools`)
`internal/devtools` (finti GitHub, GitLab, ServiceNow, ALM, SonarQube e il fornitore AI finto) e `internal/bench` non entrano nel binario di produzione: si compilano solo con il tag `devtools`.
- `make build` produce `bin/regia`, senza; `make build-dev` produce `bin/regia-dev`, con i comandi `regia dev …` (finti e dati d'esempio) e `regia bench …` e il fornitore AI «fake» sotto `--dev`.
- `make run`, `make seed`, `make e2e` e gli script `scripts/dev-*.sh` usano `bin/regia-dev`.
- Le prove Go che usano i finti hanno `//go:build devtools` (tutto `internal/itest` e i test dei client dei connettori): si lanciano con `go test -tags devtools …`. `go vet ./...` e il linter girano con e senza il tag.
- La CI controlla che `go list -deps ./cmd/regia` non contenga `internal/devtools` né `internal/bench`.
- Il pacchetto di deploy (`deploy.yml`) contiene `regia` (produzione) e `regia-dev` (per la demo); l'immagine demo (`deploy/Dockerfile.demo`) ricompila il binario con il tag.

### CI (`.github/workflows/ci.yml`)
Nessun segreto richiesto; i controlli girano in parallelo per ridurre l'attesa:
- **Frontend:** dipendenze con la cache di pnpm, contrasti dei temi, tipi, `pnpm test`, build e licenze npm. Il frontend compilato passa al job di build dei binari come artefatto.
- **Formattazione e linter:** `gofmt`, Prettier, `golangci-lint` (lunghezza e complessità delle funzioni solo sul codice cambiato), prove dei generatori e `oxlint`.
- **Test unitari Go (1/2…2/2):** partono subito in parallelo al frontend (non usano il frontend compilato né Postgres), con `go vet`, `go test -tags devtools -race` e licenze Go.
- **Build binari:** compila `bin/regia` e `bin/regia-dev` (verificando che la produzione non importi `internal/devtools` né `internal/bench`) e li pubblica come artefatto riusato dai controlli a valle e da `deploy.yml`.
- **Schema e query Demand / Aggiornamento e pacchetto firmato:** verificano catalogo dello schema, query Demand, aggiornamento dall'ultima release e installazione firmata con rollback in job separati.
- **Integrazione (1/6…6/6):** le prove di `internal/itest` divise in sei lavori paralleli da `scripts/itest-shard.sh`, con `REGIA_ITEST_REQUIRE_PG=18`; senza `-race` a ogni push, con `-race` nel giro notturno del workflow.
- **E2E smoke (`pnpm e2e:smoke`):** verifica i percorsi critici dei moduli principali usando il binario appena compilato, così il deploy dell'istanza di prova può partire appena `ci` è verde.
- **PostgreSQL esterno (16 e 18) e Immagine Docker:** verificano l'uso con Postgres esterno e la build Docker con avvio, `/healthz`, `doctor`, `backup` e arresto pulito.

Il workflow si controlla con `go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12`.

### Test end-to-end (Playwright)
`pnpm e2e` (da `web/`) esegue i test dell'interfaccia in `web/e2e/` su un server vero: `global-setup.ts` avvia `bin/regia-dev` (il binario con il tag `devtools`, `E2E_BIN` per cambiarlo) su una cartella temporanea (seed di `scripts/dev-seed.sh`, dati demo, host `e2e.localhost`, porta 8140) e a fine corsa ferma il server e cancella i dati. Servono `bin/regia-dev` con il frontend incluso e Chrome installato. **`make build-dev` da solo non ricompila il frontend**: dopo aver toccato `web/src` usa `make e2e` (o `make web build-dev`), altrimenti i test girano contro un'interfaccia vecchia e falliscono senza motivo. Gli spec sono sotto controllo dei tipi: `pnpm typecheck` (e `make vet`) li verifica con `web/e2e/tsconfig.json`, senza avviare il browser.
```bash
make e2e                                 # ricompila frontend e binario, poi esegue tutti i test
# oppure a mano: make web build-dev && cd web && E2E_BIN=bin/regia-dev pnpm e2e
cd web && pnpm e2e                       # tutti i test (circa 15 minuti), con il binario già compilato
pnpm e2e e2e/work/board.spec.ts                # un solo file
pnpm e2e --grep-invert '@readability|volumes[.]spec[.]ts' --shard=1/8  # primo job funzionale della CI
pnpm e2e:smoke                            # percorsi critici rapidi eseguiti in ci.yml
pnpm e2e:readability                      # leggibilità su tutti i moduli
pnpm e2e --headed --workers=1             # per guardarli
```
- **Variabili:** `E2E_PORT` (8140-8149), `E2E_URL` (usa un server già avviato con seed e dati demo), `E2E_BIN`, `E2E_DATA` (cartella dei dati, da non cancellare), `E2E_SEED_ARCHIVE` (archivio `.tar.zst`/`.tar.gz` preparato da `scripts/e2e-prepare-seed.sh` per saltare il seed in CI), `E2E_CHANNEL=chromium` per il browser scaricato da Playwright (`pnpm exec playwright install chromium`).
- **Cosa coprono:** login con cambio di organizzazione e MFA, portale del richiedente, stage-gate con gate bloccato, approvazione dall'inbox, analisi tecnica, Gantt, valutazione, requisiti con evidenza e deroga, board, campi personalizzati con query, editor dei processi, ⌘K, temi, graduatoria, cruscotto, 5 pagine a 375 px senza scorrimento orizzontale e un controllo di accessibilità (axe, WCAG A e AA) su tutte le pagine principali.
- **Dati:** ogni test crea i propri elementi con nomi unici e gira in parallelo agli altri sullo stesso server; un test non deve dipendere dai conteggi globali (il cruscotto, ad esempio, si restringe a un'unità creata dal test).
- **CI**. Il workflow `e2e.yml` parte sulle pull request, a ogni push su main e su avvio manuale: un job di preparazione compila una volta il binario e crea lo snapshot dei dati demo, poi otto shard funzionali, uno di leggibilità e uno di volumi girano ciascuno su una copia isolata. Il deploy dell'istanza di prova parte appena `ci` (che include `e2e:smoke`) è verde; la demo pubblica si aggiorna quando anche `e2e` è verde.

## Benchmark (architecture.md §7)
Strumento di sviluppo, incluso solo nel binario con il tag `devtools` (`make build-dev`); mai su database con dati veri.
```bash
export REGIA_ADMIN_PASSWORD='una-password-di-prova'
make build-dev
./bin/regia-dev bench seed --data ./data-bench --tenant bench --elements 1000000 --batch 10000
./bin/regia-dev serve --data ./data-bench --http 127.0.0.1:8091 &
./bin/regia-dev bench load --url http://127.0.0.1:8091 --elements 1000000 --duration 60s --concurrency 8 --pid $(pgrep -f "serve --data ./data-bench")
```
- **Spazio e tempi:** 1.000.000 elementi occupano circa 8 GB e si caricano in 8-10 minuti su un M3; 300.000 elementi, 2,3 GB e 2,5 minuti (la misura del 2026-11-24, vedi [benchmark.md](../benchmark.md)). `--batch 10000` su una macchina carica: ogni COPY deve stare nei 15 s del limite per istruzione.
- **Il generatore** (`internal/bench`) carica con COPY il 40% di richieste (con dati della domanda, 4 stakeholder, valori dei campi, storia, approvazioni) e, per il resto, i dati di tutti i moduli: impatti, valutazioni, requisiti con le celle della matrice (più una richiesta con 300 requisiti × 30 impatti), epic, story e task negli sprint di 12 team (sprint passati chiusi, quello di oggi attivo), commenti, attività, notifiche e un campo personalizzato numerico. `--only-requests` carica solo le richieste, come la prima misura.
- **Gli scenari:** liste, ricerche e query della prima misura; board (con e senza filtro), backlog, cruscotto, inbox di approvazioni, valutazioni e requisiti, notifiche, pagina di dettaglio completa (6 chiamate in parallelo più la storia), roadmap, campo numerico, ⌘K per parola e per chiave, matrice 300×30. `--only board,backlog` ne sceglie alcuni.
- **L'esito:** ogni scenario gira due volte da solo prima della misura (la prima chiamata, a freddo, è nella colonna «primo»); poi p50, p95, p99 e massimo sotto carico, confrontati con il budget (p95 100 ms, ricerca 200 ms), più la memoria massima del server (budget 50 MB). Il comando esce con errore se un budget salta.
- **Memoria:** con `REGIA_PPROF=127.0.0.1:8189` il server espone i profili di Go (solo su un indirizzo di loopback): `go tool pprof -top http://127.0.0.1:8189/debug/pprof/heap`, `.../allocs` per chi alloca di più, `.../profile?seconds=15` per la CPU. `GOMEMLIMIT` e `GOGC` sovrascrivono il limite morbido del server (30 MiB).
- **Il cruscotto** parte con una visita a ciascuna unità (il costo a freddo, 0,3-1,6 s, è nella colonna «primo»): ogni variante della vista è una voce di cache diversa.
- **Attenzione alla macchina:** la misura vale solo a macchina quieta. Con un carico di sistema alto (altri processi, altre istanze di Postgres) i p95 raddoppiano o triplicano.

Risultati e correzioni del primo benchmark: [benchmark.md](../benchmark.md). Dopo la misura si può cancellare `data-bench`, che si rigenera.


## Leggibilità su desktop, tablet e telefono

Dalla radice del progetto esegui `make web build-dev` e poi `cd web && E2E_BIN=bin/regia-dev pnpm e2e:readability`. Per riprodurre la CI usa `E2E_CHANNEL=chromium` dopo aver installato il browser con `pnpm exec playwright install chromium`.

- `e2e/pages.ts` legge i percorsi statici del router, inclusi quelli di `eaPage`. Esclude i rimandi e il consenso OAuth, che richiede parametri specifici. Per una nuova pagina parametrica o un pannello aperto aggiungi un caso in `e2e/readability.spec.ts` con dati del seed e un utente abilitato. Una prova confronta le pagine operative con i moduli attivi nel tenant demo.
- Ogni vista viene misurata a 1474×900, 1366×768, 1280×800, 1024×768, 790×1024, 768×1024, 390×844 e 350×700 pixel. A 768 appare la navigazione laterale. La prova attende il titolo, la rete, i font e il ridisegno, poi verifica lo scorrimento orizzontale della pagina e i testi compressi su righe molto corte. Tabelle e Gantt possono scorrere localmente.
- Se il difetto persiste alla seconda misura, il job fallisce. In Actions scarica `playwright-report-readability` e apri il rapporto HTML. Nel test della pagina trovi lo screenshot per ogni larghezza interessata e `leggibilita.json` con percorso, utente, testo, larghezza e righe. Le evidenze restano disponibili sette giorni.
- Il controllo misura geometria e ritorni a capo. La valutazione del contenuto e degli stati interattivi richiede anche una verifica manuale. Per esplorare menu e controlli usa `CONTROLLO_VISIVO=1 pnpm exec playwright test e2e/visual-check.spec.ts`.

## Volumi su database isolato

Il job **Volumi · percorsi critici** di `e2e.yml` usa il vero frontend e un database temporaneo dedicato. Per riprodurlo eseguire dalla radice con Node 24, PostgreSQL 18, psql e il Chromium di Playwright disponibili.

```sh
make web build-dev
cd web
E2E_BIN=bin/regia-dev E2E_CHANNEL=chromium E2E_VOLUME=1 pnpm e2e e2e/volumes.spec.ts --workers=1 --retries=0
```

Con `E2E_VOLUME=1` il setup rifiuta `E2E_URL` ed `E2E_DATA`. Il percorso riservato, il socket locale, il profilo PostgreSQL dei test e il nome della demo sono verificati prima di caricare i dati sintetici. Il setup rimuove il database dopo la prova.

Il campione aggiunge 3.000 anagrafiche, 500 applicazioni, 800 capability, 10.000 legami, 3.000 servizi, 30.000 change, 5.000 versioni fra piani e storico, 1.500 progetti, 20.000 richieste, 150.000 storie, 50.000 pagine, 100.000 segnalazioni e 254 decisioni per una stessa consegna. Il test del gate controlla che la cronologia venga richiesta solo quando la si apre e che siano raggiungibili le ultime tre decisioni. Quello di configurazione cerca un change oltre la prima pagina e verifica il ritorno all’inizio dopo un cambio del filtro. I controlli misurano il numero di elementi della pagina e la durata di apertura, verificano la leggibilità a tre larghezze e cercano record oltre la prima pagina. Si confrontano anche i conteggi della scheda e del cruscotto. I tempi dipendono dal runner. Il profilo serve a rilevare regressioni con archivi ampi e non stima la concorrenza sostenibile in produzione.

Il test funzionale `change-views-by-role.spec.ts` usa la demo ordinaria. Verifica una stessa richiesta come autore, responsabile applicativo e amministratore prima e dopo la decisione.

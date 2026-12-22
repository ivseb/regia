# Confronto delle query Demand

Questo modulo Go separato confronta tre letture su PostgreSQL 16. Il binario di Regia non importa questo modulo. Il servizio usa i pacchetti sqlc di produzione. Le prove conservano le letture di riferimento in pgx e confrontano anche la ricerca e la visibilità del servizio. Il campione comprende due letture di Demand e una del nucleo. Il punto di partenza del confronto era di 91 chiamate SQL testuali nel pacchetto Demand e 422 nella radice di engine. Restano fuori dal confronto le scritture e i piani dinamici di ricerca.

## Riprodurre il confronto

Dalla radice del progetto, con sqlc v1.30.0 nel PATH e `REGIA_PG_BIN` impostata sulla cartella dei binari di PostgreSQL 16, esegui come utente ordinario

```sh
make build-dev
scripts/demandpilot/check.sh
```

La CI esegue questi comandi. Lo script crea un cluster privato su socket Unix, applica le migrazioni con il comando di popolamento e carica 500 membri e 20.000 elementi sintetici. Le prove usano il ruolo applicativo, confrontano risultati e valori nulli, verificano l'isolamento tra organizzazioni e negano la lettura di una richiesta riservata. La modifica di riservatezza viene annullata. Lo script elimina il cluster alla fine.

Per rigenerare il codice usa solo un database di sviluppo migrato, con dati sintetici dell'organizzazione `bench`. Imposta `PILOT_URL` con l'URL del proprietario, e `PGHOST`, `PGPORT`, `PGUSER`, `PGDATABASE` per Jet sullo stesso database. Usa sqlc v1.30.0 e Jet v2.16.1 nel PATH. Dalla radice esegui

```sh
cd scripts/demandpilot
(cd sqlc && sqlc generate && sqlc vet)
./jet/generate.sh
go build ./sqlc ./jet
go test -count=1 -v .
go test -run '^$' -bench '^BenchmarkQueries$' -benchtime=3000x .
```

Senza `PILOT_URL` le prove dirette su database vengono saltate. Il [catalogo completo](../../docs/schema.md) ha un controllo di coerenza indipendente. La CI rigenera il catalogo, verifica i file di produzione con sqlc e prova gli adattatori del confronto. La generazione delle due varianti rimane un passaggio locale durante il confronto.

## Lettura

- Stima in [demand.go](../../internal/modules/demand/demand.go), registrazione delle condizioni di approvazione. La prova ripete la singola lettura interna prima che il chiamante gestisca l'assenza della riga. sqlc genera una riga tipizzata con due campi nullable. Jet controlla i riferimenti alle colonne e lascia al chiamante le destinazioni posizionali di Scan.
- Ricerca in [SearchOrgUnits](../../internal/modules/demand/demand.go). sqlc conserva l'SQL parametrico, con filtri e limite facoltativi. Jet compone solo le condizioni attive. ILIKE richiede un operatore esplicito, FETCH FIRST lascia a PostgreSQL il controllo dei limiti negativi.
- Visibilità in [ElementRefVisible](../../internal/engine/visibility/confidential_queries.go). Entrambe le varianti conservano il controllo di bozza, cancellazione e riservatezza. sqlc mostra la chiamata a conf_viewer_ok direttamente in SQL. Jet usa il nome della funzione come stringa.

Per confrontare i tre casi apri [le query sqlc](sqlc/queries.sql), [l'adattatore](sqlc/pilot.go), [le espressioni Jet](jet/queries.go) e [le prove](comparison_test.go). I descrittori Jet riguardano soltanto le tre tabelle impiegate.

## Misure locali

| Misura | Originale | sqlc | Jet |
|---|---:|---:|---:|
| Righe manuali, configurazione e script inclusi | — | 87 | 90 |
| Righe Go generate | — | 130 | 457 |
| Generazione, ms | — | 801 | 254 |
| Compilazione, ms | — | 115 | 210 |
| Stima, p95 µs | 22,88 | 21,90 | 23,00 |
| Ricerca, p95 µs | 41,65 | 38,19 | 42,40 |
| Visibilità, p95 µs | 66,11 | 54,75 | 73,19 |
| Stima, byte allocati per operazione | 816 | 816 | 3.553 |
| Ricerca, byte allocati per operazione | 1.776 | 1.792 | 7.528 |
| Visibilità, byte allocati per operazione | 656 | 672 | 7.008 |

Mac arm64, PostgreSQL 16 e connessione locale. Righe fisiche escluse le parti condivise. Per generazione e compilazione si usa la mediana di cinque esecuzioni alternate, forzando la ricompilazione dei pacchetti del modulo con le dipendenze in cache. Il costo di sqlc include la lettura delle migrazioni e l'analisi sul database.

Per le letture si usa la mediana dei p95 delle sei permutazioni di esecuzione delle tre varianti, 3.000 operazioni per caso e una lettura iniziale fuori misura. Il termine di ricerca è `a`, il limite è 2. La prova misura anche il trasferimento nella struttura comune. Le allocazioni sono quelle del client Go per operazione. La variabilità del server locale limita le conclusioni sulle differenze di pochi microsecondi. La prova di visibilità con Jet supera del 10,7% il p95 del codice attuale in questo campione.

## Prova di rinomina

Su una copia temporanea aggiungi una migrazione che rinomina `ext_demand.estimate_high_cents` in `forecast_high_cents`. Applica la migrazione anche al database di prova e rigenera il catalogo. Il descrittore cambia nome. In questo campione una sola query usa quella colonna.

| Fase | Originale | sqlc | Jet |
|---|---|---|---|
| Compilazione con file precedenti | 0 errori | 0 errori | 0 errori |
| Esecuzione con file precedenti | 1 errore 42703 | 1 errore 42703 | 1 errore 42703 |
| Dopo rigenerazione | 0 errori in compilazione | 1 errore in queries.sql alla generazione e alla verifica | 1 campo inesistente in queries.go in compilazione |

Una generazione fallita deve interrompere il processo prima che vengano usati file obsoleti. Sul campione sqlc conserva le espressioni PostgreSQL, richiede meno codice generato e alloca meno memoria per lettura. È la scelta proposta per queste query. Per valutare una seconda libreria occorre un beneficio misurato su filtri più articolati.

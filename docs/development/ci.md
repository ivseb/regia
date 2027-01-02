# Dal push alla pubblicazione

## Quale commit può arrivare su un ambiente

Su ogni push applicabile a `main`, [ci](../../.github/workflows/ci.yml) e [e2e](../../.github/workflows/e2e.yml) partono in parallelo. [deploy](../../.github/workflows/deploy.yml) rilegge la punta di `main` e considera i risultati dei push per quello SHA. Ignora i commit già superati al momento del controllo, le prove manuali e i risultati delle pull request.

| Destinazione | Condizione | Eseguibile | Ambiente in Regia |
| --- | --- | --- | --- |
| Istanza di prova | CI riuscita | `regia` | `REGIA_AMBIENTE`, altrimenti `prod` |
| Demo pubblica | CI ed E2E riusciti, prova installata | `regia-dev` | `demo` |

La CI conserva i binari Linux e la versione per sette giorni. Il primo deploy prepara il manifesto con commit, versione e impronte dei due binari e degli script. Firma con `DEPLOY_FIRMA` e conserva il pacchetto per quattordici giorni. Il nome include l'esecuzione CI e il tentativo. Quando arriva l'esito E2E, il deploy cerca il pacchetto di un deploy riuscito per quella build e ricontrolla manifesto e contenuto. L'installatore verifica la firma. Se non trova un pacchetto riutilizzabile, deve poter scaricare i binari originali dalla CI. A scadenza avvenuta, ripetere la CI del push.

L'analisi e la dichiarazione di installazione usano l'impronta dell'eseguibile della destinazione. Con `REGIA_DEPLOY_POLICY=enforce` occorre anche l'esito positivo del gate per tutte le destinazioni previste. Con `observe` o senza variabile l'analisi procede in parallelo. Per registrare le prove del commit con `REGIA_TOKEN`, impostare `REGIA_SERVICE_ID` all'identificativo del servizio in Regia. Lasciarlo vuoto per mantenere solo scansione, eventuale gate e dichiarazione.

Sul push a `main` il job E2E prepara il browser e il catalogo mentre la CI compila. Appena disponibile scarica `binari-linux-amd64` dallo stesso push ed esegue `regia-dev`. Pull request e avvii manuali compilano autonomamente. Prima di promuovere la demo il deploy verifica sempre che il binario sia quello provato, anche quando la registrazione delle evidenze è disattivata. Se la CI è stata ripetuta e l'impronta è cambiata, ripetere anche E2E sullo stesso push.

I due workflow conservano per quattordici giorni l'artefatto `fingerprints`. Per registrare un esito di qualità della CI o una prova E2E della demo, il deploy confronta versione, commit e SHA-256 della rispettiva esecuzione con il pacchetto firmato. Una differenza ferma la registrazione della prova e rende visibile il problema nel job di analisi. Con la politica `observe` l'installazione può comunque proseguire.

Se l'installazione è riuscita ma la registrazione fallisce, ripetere solo il job **Regia, deploy dichiarati** dalla stessa esecuzione. Il riferimento resta l'URL del giro e il client può ritentare anche una risposta 522. Un avvio manuale dell'intero deploy richiede di nuovo l'installazione della punta corrente.

## Dove cercare i rallentamenti

- Nei sei gruppi di integrazione controllare durata della compilazione comune, numero di durate note e tempo per gruppo. I dati arrivano dall'ultima CI riuscita su `main` dello stesso tipo, con e senza rilevazione delle corse. Senza storico il costo iniziale è uguale per tutte le prove. La variabile facoltativa `REGIA_ITEST_CACHE=split` separa le cache dei due tipi di compilazione.
- Nel job dello schema confrontare i tempi di generazione e verifica per pacchetto. I pacchetti con più SQL entrano per primi nella coda. `SQLC_JOBS` limita il numero di processi contemporanei.
- Nei riepiloghi E2E leggere i casi instabili anche a esito positivo. Il rapporto Playwright e le tracce del gruppo restano disponibili per sette giorni in caso di fallimento o nuovo tentativo riuscito. Il controllo finale confronta gli identificativi con il catalogo iniziale, inclusi i casi saltati. Leggibilità e volumi hanno gruppi dedicati.
- L'artefatto `e2e-times` contiene le durate in millisecondi per file. Per aggiornare `scripts/ci/e2e-times.json` usare la mediana per file di più esecuzioni riuscite e confrontabili. Un file nuovo parte da dieci secondi. Senza storico valido si torna alla suddivisione ordinaria. Per conservare le foto aggiuntive del piano documentale impostare `E2E_PHOTOS=1`.

Per valutare i cambiamenti confrontare, a parità di evento, la mediana e il 90° percentile dei tempi dal push alla fine di CI e di E2E. Separare le attese in coda, i tentativi ripetuti e i minuti complessivi di esecuzione. Per il deploy contare anche installazioni riuscite con dichiarazione fallita e riusi del pacchetto firmato.

## Verificare un rilascio

L'avvio manuale di [release](../../.github/workflows/release.yml) costruisce archivi e immagini senza pubblicare. Un push di un tag `vX.Y.Z` richiede entrambe le verifiche riuscite per il push dello stesso commit su `main`. Un commit escluso dai filtri per percorso non produce quelle verifiche. Se le verifiche sono ancora in corso, aspettarne l'esito e rieseguire il rilascio del tag.

1. Per i quattro archivi Linux e macOS verificare le somme in `SHA256SUMS`. Ogni binario e ogni variante delle immagini ha una distinta CycloneDX.
2. [images](../../.github/workflows/images.yml) avvia produzione e demo su runner nativi AMD64 e ARM64. Per la demo con dati precaricati verifica anche l'inventario dei pacchetti, l'accesso, i dati e il riavvio. I due artefatti `verified-*` durano tre giorni.
3. Il job di pubblicazione ricontrolla il tag, prepara una bozza e carica le immagini degli artefatti solo dopo averne confrontato gli identificativi. Compone gli indici a due architetture con etichette `candidate-*` specifiche del tentativo. Genera attestazioni di provenienza per gli archivi e i digest degli indici. Pubblica la versione, rende visibile il rilascio e aggiorna per ultime le etichette mobili.
4. In caso di interruzione controllare bozza, versione e indici su GHCR prima di ripetere il job. Le operazioni su GitHub e sul registro sono separate. Si può riprendere una bozza. Se il rilascio è già pubblico il job si ferma per evitare di sovrascriverlo. Per ripristinare un'etichetta usare il digest verificato della variante corrispondente.

[Il controllo notturno](../../.github/workflows/nightly-image.yml) usa il codice dell'ultimo rilascio e la ricetta di produzione di `main`. Confronta per architettura i problemi correggibili dei pacchetti Alpine e della libreria standard Go usando la stessa banca dati prima e dopo. Pubblica se almeno una architettura migliora e nessuna peggiora. `forza` ammette la parità. Verifica nuovamente versione e commit, conserva la revisione con data ed esecuzione e avvia l'analisi della versione aggiornata.

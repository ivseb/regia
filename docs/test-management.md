# Gestione dei test

Regia può gestire i test da sola, al posto di ALM/Quality Center, oppure leggerli da ALM. Le due strade danno gli stessi numeri alla certificazione del rilascio, al gate e alle evidenze per l'audit.

| Strada | Quando | Guida |
|---|---|---|
| **ALM resta lo strumento dei test** | i QA lavorano in ALM; Regia legge test set, esiti e difetti | [ALM/Quality Center](devsecops-alm.md) |
| **Regia gestisce i test** | piano dei test, cicli ed esecuzione in Regia | questa pagina |

Il modulo si accende da **Configurazione → Moduli → Gestione dei test**; il modello di avvio banca/assicurazione lo accende già. Accenderlo lo prepara: il tipo «Caso di test», il suo processo, i ruoli «Responsabile dei test» e «Tester» e il collegamento «verifica».

## Piano dei test

Dove: **Lavoro → Test**.

![Il piano dei test: le cartelle a sinistra, i casi con chiave, tipo, numero di passi ed esito a destra](img/test-plan.webp)

I casi di test stanno negli spazi di lavoro, accanto alle story che verificano. Ogni spazio ha il suo piano, diviso in **cartelle** ad albero.
- A sinistra le cartelle, con il numero di casi (una cartella conta anche le sue sottocartelle).
- A destra i casi della cartella scelta, con tipo, numero di passi, cosa verificano e l'ultimo esito.
- Si cerca per titolo, chiave (`WEB-12`) o identificativo del test automatico.
- Sul telefono la cartella si sceglie dall'elenco sopra i casi.

Una cartella si rinomina o si cancella con **Rinomina o cancella**. Si cancella solo se è vuota.

## Un caso di test

**Nuovo caso** chiede titolo, cartella, tipo (manuale o automatico), applicazione ed eventualmente l'elemento che verifica. Poi si apre la pagina del caso, nella scheda **Passi**:
- **precondizioni**: cosa deve essere vero prima di cominciare;
- **passi**: per ognuno l'azione, il risultato atteso e i dati da usare. I passi si spostano con ↑ e ↓;
- **Salva i passi** crea una versione nuova. Le versioni precedenti restano e si aprono da **Mostra le versioni**: un'esecuzione ricorda la versione che ha eseguito.

Se qualcuno salva i passi mentre li stai scrivendo, Regia te lo dice invece di sovrascrivere.

Il caso è un elemento come gli altri: ha un processo (Bozza → In revisione → Pronto, più Obsoleto), commenti, storia, campi personalizzati e ricerca. Un caso obsoleto non compare più nel piano, ma le sue esecuzioni passate restano.

### Test automatici

Un caso **automatico** ha un **identificativo**: per JUnit è `classname.name`, per esempio `it.azienda.OrdiniTest.creaOrdine`. I risultati della pipeline si attaccano al caso con quell'identificativo. L'identificativo è unico per applicazione.

## Copertura

Un caso **verifica** una story, un'epic, un bug o un requisito: si collega nella scheda Passi, in «Cosa verifica».

Nella pagina di story, epic, bug e requisiti compare la scheda **Test**, con i casi che li verificano e l'ultimo esito. Per un'epic contano anche i casi delle sue story.

### Criteri di accettazione

La story ha il campo **Criteri di accettazione**: un testo lungo in Markdown, di solito un criterio per riga in un elenco. Nella scheda della story si legge con gli elenchi e il grassetto, come la descrizione. È un campo di sistema del lavoro: nelle organizzazioni nuove c'è da subito, in quelle esistenti arriva con l'aggiornamento (`regia tenant provision`). Servono a chi sviluppa, a chi collauda e ai casi proposti dall'AI.

### Casi di test proposti dall'AI

Se l'AI è accesa e la funzione **Casi di test dalla story** ha un modello ([Intelligenza artificiale](ai.md), sezione 12), nella scheda **Test** di una story chi può scrivere casi trova **Proponi casi di test**.

- L'AI legge, con i tuoi permessi, la story (titolo, descrizione, criteri di accettazione), i requisiti e i bug collegati e i casi che già la verificano, con i loro passi.
- Propone fino a **sei casi nuovi**: titolo, precondizioni, passi (azione, risultato atteso, dati), il motivo (quale criterio, requisito o bug verifica) e la confidenza (alta se verifica un criterio scritto, media se lo ricava dalla descrizione, bassa se è un'ipotesi).
- Regia toglie i **doppioni** dei casi esistenti (stesso titolo) e i casi senza passi, e lo dice.

**Decidere.** Ogni proposta ha una casella e il titolo modificabile; **Modifica** apre anche le precondizioni e i passi (azione, risultato atteso, dati), con l'aggiunta e la rimozione dei passi:
- **Crea i casi selezionati** crea i casi spuntati, come li hai lasciati, nello spazio della story, in Bozza, con i passi e la relazione «verifica» verso la story;
- **Scarta** toglie le proposte spuntate.

Niente si crea finché non scegli. Le proposte restano finché non decidi, così riaprendo la scheda non si rifà la chiamata; le vedi solo tu. **Proponi di nuovo** sostituisce quelle ancora aperte. I casi creati si rileggono e si completano dal piano dei test come gli altri; gli esiti (create, modificate, scartate) contano nella **resa delle proposte** del consumo dell'AI.

## Cicli di test

Dove: **Lavoro → Test → Cicli**.

![Un ciclo di regressione: applicazione, versione e ambiente, avanzamento come lo conta il gate, esito di ogni caso e il bug creato dal passo fallito](img/test-cycle.webp)

Un **ciclo** raccoglie i casi da eseguire su una versione di un'applicazione, in un ambiente. **Nuovo ciclo** chiede:
- nome, applicazione, versione e ambiente (per esempio «collaudo»);
- il **numero di change**: collega il ciclo alla certificazione del rilascio e al gate di quel change, come un test set di ALM;
- le date di inizio e fine, e le note.

**Pianifica casi** aggiunge tutti i casi di una cartella (con le sottocartelle) o un caso alla volta, con chi li esegue. I casi obsoleti e quelli già nel ciclo si saltano.

Nella pagina del ciclo:
- la percentuale eseguita (sul totale senza i non applicabili, come il gate) e i numeri per esito;
- i casi pianificati con l'ultimo esito, chi li esegue e i bug aperti, filtrabili per esito;
- i difetti trovati, aperti e chiusi.

**Chiudi il ciclo** impedisce nuove esecuzioni; **Riapri il ciclo** le permette di nuovo. Un caso con esecuzioni non si toglie dal ciclo: si segna come non applicabile.

In cima alla pagina dei cicli, **Da eseguire** elenca i casi assegnati a te nei cicli aperti.

### Aprire i test di un rilascio

Da [Rilasci](releases.md) segui **Verifica UAT** sul componente. Il collegamento a `/test/cycles` imposta `app`, `versione`, `change`, `tipo=accettazione` e `stato=all`. Include quindi anche i cicli conclusi. Se non trovi un ciclo verifica i filtri prima di crearne un altro.

Nel ciclo di accettazione con casi pianificati espandi **Stato attuale dei casi**. Leggi lo stato e confronta la revisione eseguita con quella attuale. Se sono diverse, verifica cosa è cambiato e quali prove ripetere. La richiesta di firma conserva la revisione eseguita e lo stato rilevato. Vedi il [tutorial con esecuzione e apertura del difetto](guide/07-test.md).

### Regressione per rischio

Nella pagina di un ciclo aperto, chi può scrivere casi trova **Proponi la regressione**. Serve l'applicazione del ciclo: da lì Regia sa quali servizi guardare. Regia cerca, con i tuoi permessi, i casi da rieseguire e per ognuno dà un **punteggio di rischio** con i motivi:

| Motivo | Peso |
|---|---|
| il caso verifica un elemento **cambiato in questa versione** (o il suo genitore): un elemento con commit sui servizi dell'applicazione | 5 |
| il caso verifica lavoro passato che ha toccato **file cambiati adesso** (stesso percorso) | 4 |
| l'ultima esecuzione del caso, negli ultimi 90 giorni, è **fallita o bloccata** | 3 |
| il caso verifica **bug aperti** | 2, fino a 4 |
| il caso è di un'**applicazione dipendente** nel grafo dell'architettura (fino a tre passi) | 2, 1 se non diretta |
| il caso è dell'applicazione del ciclo (da solo non basta) | 1 |

**Cosa è cambiato.** Per ogni servizio dell'applicazione: se c'è un rilascio con la versione del ciclo, i commit della sua finestra (come nella pagina del rilascio); altrimenti i commit dopo l'ultimo rilascio in produzione. I file cambiati arrivano dai connettori GitHub e Gitea o dall'[API di push dei commit](devsecops-api.md): solo percorso e righe, mai il contenuto. Sopra l'elenco Regia dice su cosa si è basata.

**Con l'AI.** Se la funzione **Regressione per rischio** ha un modello ([Intelligenza artificiale](ai.md), sezione 13), l'AI ordina i casi e spiega ciascuno in una riga; sotto restano i motivi calcolati da Regia. Senza AI, o se l'AI non risponde, la proposta c'è lo stesso, nell'ordine del punteggio.

**Decidere.** Spunti i casi (anche **Seleziona tutti**) e **Aggiungi al ciclo**, oppure **Scarta**. Niente si aggiunge finché non scegli. Le proposte restano finché non decidi e le vedi solo tu; **Ricalcola** sostituisce quelle ancora aperte. I casi già nel ciclo, obsoleti o che non puoi leggere non si propongono. Al massimo 40 casi per volta.

## Eseguire un test

**Esegui** su un caso pianificato apre l'esecuzione. Se un'esecuzione è già in corso, **Riprendi** la riapre dove era rimasta, anche da un'altra persona.

L'esecuzione copia i passi della versione attuale del caso: se il caso cambia dopo, l'esecuzione resta com'era. Per ogni passo:
- azione, dati e risultato atteso;
- quattro pulsanti: **Superato**, **Fallito**, **Bloccato**, **N/A**. Registrato un passo, la pagina porta al successivo;
- il **risultato effettivo**, che compare da solo per un passo fallito o bloccato.

**Concludi** calcola l'esito dai passi: un passo fallito fa fallire il test, poi conta un passo bloccato; tutti superati o non applicabili danno «superato»; altrimenti il test resta «non completato». Un caso senza passi chiede l'esito complessivo. L'esito va sul caso pianificato, ed è quello che contano la certificazione e il gate.

**Annulla l'esecuzione** la cancella, se non ha aperto bug.

La pagina è pensata per il telefono: i pulsanti sono grandi e non serve scorrere in orizzontale.

### Bug dal passo

Su un passo fallito, **Crea il bug da questo passo** apre un bug nello spazio scelto, con la priorità scelta. La descrizione si compone da sola:
- caso di test, ciclo, versione, ambiente e change;
- passo, dati, risultato atteso ed effettivo.

Il bug:
- è un **difetto del ciclo** e del suo change: compare nella certificazione del rilascio e conta nella regola del gate «Test del change» per la sua gravità (Bloccante = critica, Alta = alta, Normale = media, Bassa = bassa);
- segue il suo processo: quando il bug arriva in una fase finale, il difetto si chiude da solo;
- è **verificato dal caso** che l'ha trovato: nella scheda «Test» del bug si vede quando il caso, rieseguito, torna superato.

### Storia delle esecuzioni

Nella pagina del caso, **Esecuzioni** elenca tutte le esecuzioni del caso, in tutti i cicli, con esito, versione, ambiente e chi l'ha eseguito.

## Tipo del ciclo e criteri di uscita

Ogni ciclo può avere un **tipo**: sistema, integrazione, accettazione (UAT), regressione, prestazioni, sicurezza. I cicli importati da ALM o creati prima restano «senza tipo» finché non lo si indica. Nell'elenco dei cicli si filtra per tipo. Il ciclo può anche appartenere a un **progetto**: serve per la matrice di tracciabilità, e allora la firma la mette la referente di business del progetto. Se un solo progetto ha lavoro sull'applicazione del ciclo, Regia lo propone.

I **criteri di uscita** dicono quando il ciclo può dirsi finito. Ognuno è una riga scritta in parole semplici, con l'esito:
- una percentuale minima di casi conclusi, di partenza il 100%. Si contano i superati e i falliti sul totale dei casi applicabili. Un blocco o una prova incompleta resta da concludere. Se nessun caso è applicabile, la soglia richiesta non è raggiunta;
- quanti casi falliti e quanti bloccati si tollerano (zero, di partenza);
- quanti difetti aperti per gravità: critici e alti (zero, di partenza), medi;
- per l’accettazione, almeno un esito finale per ogni elemento collegato ai casi del ciclo. Occorre almeno un collegamento. La matrice del progetto aiuta a rilevare gli elementi non associati.

I valori di partenza dipendono dal tipo. L'amministratore dei test li cambia per l'organizzazione in **Configurazione → Test**; chi gestisce il ciclo può cambiarli solo per quel ciclo (**Cambia i criteri**). I campi lasciati vuoti seguono il valore più generale.

## Riutilizzare un piano e provare le varianti

In **Pianifica casi** scegli la libreria oppure un ciclo precedente della stessa applicazione. Il riuso riprende i riferimenti ai casi visibili ancora attivi e le loro combinazioni. Assegna un tester per il nuovo ciclo. Le prove precedenti restano nel loro storico.

Per esempio, in un passo inserisci `Apri {{canale}}` e nel risultato atteso `Vedi il profilo {{ruolo}}`. In **Varianti e parametri** inserisci una riga per combinazione.

```text
ruolo=cliente, canale=app
ruolo=cliente, canale=web
ruolo=agente, canale=app
ruolo=agente, canale=web
```

Il piano conterrà quattro istanze dello stesso caso. Ripetendo una di queste prove si conserva il tentativo precedente. Conta l’ultimo esito della singola istanza. La matrice mette in evidenza l’esito peggiore fra le varianti dell’ultimo ciclo pertinente. I parametri sono valori letterali registrati nello storico. Usa dati sintetici.

## Accettazione del business

Un ciclo di tipo **accettazione** con i criteri soddisfatti si fa firmare dal business. Deve dire che cosa si consegna: un progetto, un change, oppure un'applicazione con la sua versione.

1. Chi gestisce i test, o il responsabile del progetto, apre il ciclo e preme **Chiedi l'accettazione**. Se un criterio non è soddisfatto, Regia dice quale, con la frase di quella riga.
2. La **referente di business** trova il passo in **Da decidere** nel portale e lo apre. Non ha bisogno del ruolo «Lettore»: vede solo il riepilogo da firmare, cioè i criteri, l'ultimo esito di ogni caso, i difetti aperti e le prime righe della matrice di tracciabilità. Non vede il resto del lavoro.
3. **Firma**, oppure **Respinge** con una nota (obbligatoria). Chi ha chiesto non può firmare la propria richiesta.

Dopo la firma il ciclo mostra «Firmata da…, il…» e la storia del progetto lo registra. Se la firma è respinta, si corregge il ciclo e si chiede di nuovo. **Se dopo la firma cambia qualcosa** (un caso aggiunto o tolto, un esito diverso), la firma **decade** e la storia dice perché: va richiesta di nuovo.

### Senza progetto

Chi può firmare lo dice sempre «Chi approva», alla voce «Accettazione dei test (UAT)»: di partenza è il responsabile di business. Con un progetto la persona si cerca nel progetto. Senza progetto si cerca, in quest'ordine, dove il ruolo è assegnato:

1. sul **change** del ciclo;
2. sulla **richiesta** da cui il change nasce;
3. sull'**applicazione** del ciclo, oppure sull'unica applicazione toccata dal change.

Chi ha il ruolo proprio lì viene prima di chi lo ha per tutto il reparto o per l'organizzazione. Il ciclo scrive chi firmerà prima ancora di chiederlo. Se non c'è nessuno, dice quale ruolo manca e dove indicarlo: di solito nella pagina dell'applicazione, in **Persone e ruoli**.

Oltre a chi gestisce i test, può chiedere la firma il responsabile del change o dell'applicazione. La storia dell'elemento su cui si firma registra richiesta, firma e decadenza.

### Cicli importati

Anche un ciclo importato si fa firmare, purché abbia almeno un esito. Chi gestisce i test preme **Indica tipo e consegna** e sceglie tipo, progetto, applicazione, versione e change. Nome, date ed esiti restano quelli dello strumento di origine. Ciò che si indica in Regia resta anche se la migrazione si riesegue. Se la migrazione porta un esito diverso, la firma decade.

I test set letti in diretta dal connettore ALM restano in sola lettura: per farli firmare si importano.

Lo stesso riepilogo da firmare serve per i **documenti controllati**: chi ha solo il ruolo «Richiedente» e deve approvare una versione ne vede il testo dal portale, senza leggere lo spazio della documentazione.

### Nei cancelli e nel gate

- Nei cancelli di fase e nelle condizioni dei progetti, il fatto `acceptance_signed` dice se un ciclo di accettazione del progetto è firmato. Ci sono anche `cycles_criteria_unmet` e `open_failed_tests`.
- La regola **UAT firmato** richiede la versione effettiva del rilascio. Una firma di un’altra versione non passa sul solo numero di change. Per la stessa applicazione e versione il ciclo dello stesso change ha precedenza su quello privo di numero. A parità di corrispondenza conta il ciclo più recente. Una condizione che esclude il percorso resta valida.
- Un ciclo senza applicazione o senza versione si può firmare, ma il gate non lo riconosce: la pagina del ciclo lo dice prima della richiesta.
- Alla richiesta di firma si vincolano anche applicazione, versione, ambiente e change. Per ripetere il collaudo su una nuova versione crea un ciclo e riusa il piano precedente. La firma rimane sulla consegna originale.


## Matrice di tracciabilità

Dove: nel progetto, scheda **Tracciabilità**.

Per ogni epic, storia, bug e requisito del progetto: i casi di test che lo provano, il requisito di business da cui discende, l'esito per tipo di ciclo (sistema, accettazione e gli altri usati) e i difetti aperti. Ciò che **non è coperto da nessun caso** sta in cima, evidenziato. Si può filtrare su «solo ciò che non è coperto» e «solo con difetti aperti». **Scarica CSV** dà lo stesso elenco per Excel (separatore punto e virgola, intestazioni nella lingua di chi scarica).

## Certificazione e gate

Un ciclo con il numero di change conta come un test set di ALM:
- nella **certificazione del rilascio**, sezione Test, compare una riga per ciclo con origine «Regia»;
- la regola del gate **Test del change** conta i suoi casi (falliti, bloccati, eseguiti) e i bug aperti;
- l'evidenza «Esito dei test del change» per l'audit nasce allo stesso modo.

Un change può avere insieme test set letti da ALM e cicli di Regia: si sommano.

La regola **UAT firmato** (vedi sopra) è una regola a parte, che guarda l'accettazione e non i numeri dei casi.

## Strumento dei test

Dove: **Configurazione → Gestione dei test**. Serve il permesso «Configurare la gestione dei test» o l'amministrazione dell'organizzazione.

Lo **strumento dei test** dice quali risultati contano per la certificazione del rilascio, il gate e le evidenze:

| Scelta | Cosa conta | Quando |
|---|---|---|
| **ALM/Quality Center** | solo i test set letti da ALM | ALM resta lo strumento dei test |
| **Regia** | i cicli di Regia, i test automatici da JUnit e lo storico importato da ALM | Regia ha preso il posto di ALM |
| **Entrambi** (predefinito) | tutto | chi usa una sola fonte, o il periodo di passaggio |

**Applicazioni con uno strumento diverso:** un'applicazione può scegliere diversamente dall'organizzazione. Così si passa da ALM a Regia un'applicazione alla volta: l'organizzazione resta su ALM, l'applicazione migrata usa Regia. I test set senza applicazione seguono l'organizzazione.

Con «ALM» i cicli di Regia restano visibili e si possono usare, ma non contano; con «Regia» i test set di ALM restano visibili nel connettore, ma non contano.

**Nessun test conta due volte.** Con «Entrambi», un test set o un difetto di ALM che è stato migrato in Regia e che il connettore continua a leggere conta una volta sola: vale la copia migrata, la lettura del connettore si ignora. Test diversi di ALM e di Regia invece si sommano: se gli stessi test automatici arrivano sia da ALM sia da JUnit, scegli per quell'applicazione uno strumento solo.

La lettura di ALM non tocca mai cicli, casi ed esecuzioni di Regia, né quelli migrati: scrive solo le sue righe.

## Test automatici da JUnit

La pipeline manda il file **JUnit XML** dei test, il formato comune di Java (Surefire, Gradle), JavaScript (Jest, Vitest), Python (pytest), .NET e altri:

```bash
curl -X POST "https://regia.azienda.it/api/v1/testing/junit?application=ORD&version=$VERSIONE&environment=ci&change=$CHANGE" \
  -H "Authorization: Bearer $REGIA_TOKEN" \
  -H "Content-Type: application/xml" \
  --data-binary @target/surefire-reports/TEST-risultati.xml
```

- Il token ha il permesso «Inviare i dati delle pipeline», quello del ruolo Pipeline (oppure «Eseguire i test»).
- **Parametri:** `application` (codice, chiave o id; obbligatorio), `version`, `environment`, `change`, `cycle` (nome del ciclo; di solito «Automatici · versione · ambiente»), `space`.
- Ogni test diventa un **caso automatico** con identificativo `classname.name`, creato la prima volta nella cartella «Automatici / nome della suite». Lo spazio è quello indicato, o quello scelto in configurazione, o quello dei casi già esistenti dell'applicazione.
- Ogni test diventa anche un'**esecuzione** nel ciclo automatico di applicazione, versione, ambiente e change. Un `<failure>` o un `<error>` è un fallimento, con il messaggio nella storia del caso; uno `<skipped>` è «non applicabile».
- Lo stesso file rimandato non crea doppioni (la risposta dice `"duplicate": true`). Il file può essere compresso con `Content-Encoding: gzip`, fino a 32 MB; al massimo 5000 test per file.
- Con il numero di change, i test automatici entrano nella certificazione e nel gate come i cicli manuali.
- Risposta ed errori: [API dei test automatici](api-test.md).

## Migrazione da ALM con lo storico

Dove: **Lavoro → Test → Migrazione da ALM**. Serve il permesso «Configurare la gestione dei test» e un'integrazione del [connettore ALM](devsecops-alm.md): la migrazione usa le sue credenziali e **legge soltanto**.

1. Scegli l'integrazione e il progetto, lo **spazio** in cui nascono i casi e l'**applicazione**.
2. Scegli cosa portare: il Test Plan c'è sempre; poi lo storico delle esecuzioni (anche solo da una data), gli esiti dei passi, i difetti.
3. **Anteprima** legge da ALM quante cartelle, casi, passi, test set, esecuzioni, difetti e allegati ci sono, e chi ha eseguito i test.
4. Abbina gli **utenti di ALM alle persone di Regia**: le esecuzioni importate portano il loro nome. Regia propone l'abbinamento dall'email o dal nome; senza abbinamento resta il nome utente di ALM.
5. **Avvia la migrazione**. Gira in background: la pagina mostra fase e numeri. Si può fermare.

Cosa diventa cosa:

| In ALM | In Regia |
|---|---|
| Cartelle del Test Plan | cartelle del piano dei test |
| Test, con descrizione e passi | casi di test con i passi (azione e risultato atteso), senza formattazione HTML; Ready diventa «Pronto» |
| Test set del Test Lab, con i test pianificati | cicli chiusi, con il numero di change e gli esiti attuali |
| Esecuzioni e passi eseguiti | storia delle esecuzioni dei casi, con chi le ha eseguite e gli esiti dei passi |
| Difetti | difetti dei cicli e dei change; quelli ancora aperti diventano **bug** di Regia nello spazio scelto |
| Allegati | link ad ALM nella pagina del caso e dell'esecuzione: i file restano in ALM |

Dopo la migrazione:
- i casi si curano in Regia: si modificano, si pianificano nei cicli nuovi, si eseguono;
- lo storico conta nella certificazione del rilascio (origine «storico ALM») se lo strumento dei test dell'applicazione è «Regia» o «Entrambi»;
- **Passa l'applicazione a Regia** imposta Regia come strumento dei test dell'applicazione migrata.

**Riesegui** legge di nuovo il progetto e aggiunge solo ciò che manca o è cambiato (nuove esecuzioni, stato dei difetti): i casi già migrati non si sovrascrivono. **Annulla la migrazione** toglie tutto ciò che è stato migrato da quel progetto; ALM non cambia mai. Se per un ciclo migrato è già stata chiesta la firma del business, la migrazione non si annulla più.

## Permessi

| Permesso | Ruolo | Cosa permette |
|---|---|---|
| Scrivere i casi di test (`testing.write`) | Responsabile dei test | casi, passi, cartelle, cicli |
| Eseguire i test (`testing.execute`) | Responsabile dei test, Tester | esecuzione e bug dai passi |
| Configurare la gestione dei test (`testing.admin`) | Responsabile dei test | preparazione e scelta dello strumento dei test |
| Chiedere l'accettazione | Responsabile dei test; responsabile del progetto oppure, senza progetto, del change o dell'applicazione | richiesta di firma del ciclo di accettazione |
| Firmare l'accettazione | Referente di business del progetto oppure, senza progetto, del change, della richiesta o dell'applicazione | firma dal portale, anche con il solo ruolo «Richiedente» |
| Inviare i dati delle pipeline (`devsecops.write`) | Pipeline | risultati JUnit |

Leggere il piano richiede solo di leggere gli elementi. In uno spazio riservato valgono i ruoli sullo spazio, come per gli altri elementi.

## Provarlo

Con i dati di esempio (`scripts/dev-demo-data.sh`) il modulo è acceso e nello spazio **WEB** ci sono le cartelle «Area riservata» e «API» con alcuni casi, e il ciclo «Regressione area riservata 3.2» assegnato all'amministratore.

Per la migrazione: `regia dev fake-alm` (binario di sviluppo: `make build-dev`) avvia un finto ALM con il Test Plan e lo storico ([guida ALM](devsecops-alm.md#9-provarlo)); crea l'integrazione e poi la migrazione del progetto `QUALITA/Pagamenti` o `QUALITA/Ordini_online`.

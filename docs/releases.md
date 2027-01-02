# Rilasci, note di rilascio e certificazione

## Da dove parto?

| Cosa devo fare | Dove vado | Cosa succede |
| --- | --- | --- |
| Organizzare una versione | Rilasci → Pianifica un rilascio | Scelgo versione, contenuto, ambiente e data. Posso collegare un change esistente anche in seguito. |
| Chiedere di intervenire | Rilasci → Nuovo change | Registro l'intervento, completo il piano con rischio, finestra e ripristino, poi chiedo l'autorizzazione dalla scheda. |
| Seguire una richiesta | Registro change → Creati da me | Apro la scheda. Distinguo chi prepara il piano, chi ha chiesto l'autorizzazione e chi è chiamato a decidere. Per una richiesta predisposta da altri uso Tutti. |
| Decidere | Rilasci → Le mie decisioni | Trovo i passi assegnati a me o ricevuti per delega. Posso esaminare la richiesta in Approvazioni, oppure entrare nel fascicolo se serve una seduta. |
| Preparare una seduta | CAB e sedute | Controllo versione del fascicolo, conflitti, condizioni ed evidenze. Segnare la lettura serve a riconoscere le successive modifiche. |
| Ritrovare una versione | Tutti i rilasci | Cerco versione, applicazione o servizio. Posso combinare la ricerca con il filtro per change, ambiente e stato. |

Per esempio, per aggiornare insieme portale e servizio di calcolo del premio preparo due versioni. Se condividono finestra, responsabilità e autorizzazione, posso collegarle allo stesso change. Il rilascio rimane un piano fino alla consegna. L'autorizzazione riguarda l'intervento, mentre il gate controlla la specifica versione e destinazione. L'effettiva installazione richiede la relativa evidenza.

Il percorso dipende dalla politica dell'organizzazione. Le regole iniziali indirizzano il rischio alto al CAB, le emergenze al CAB ristretto e le altre valutazioni al responsabile dell'applicazione. Un modello standard approvato vale solo alle condizioni previste. Di norma presidente o segretario registrano l'esito in seduta con quorum. L'amministratore conserva le facoltà d'ufficio e vede separatamente gli incarichi personali.

Il registro comprende anche change privi di versione o finestra. Si possono condividere i collegamenti `/change/calendar?vista=registro` e `/change/calendar?vista=registro&filtro=decisioni`. Chi li apre vede i dati consentiti al proprio profilo.

### Come leggere il calendario del CAB

* **Sedute da svolgere** raccoglie le riunioni pianificate e convocate.
* **Da verbalizzare** mostra le sedute svolte e il numero di decisioni registrate. Apri la seduta per verificare gli esiti e completare il verbale.
* **Archivio delle sedute** raccoglie le riunioni verbalizzate o annullate.

Per verificare le versioni incluse in una decisione, apri il [perimetro del change](change.md#cosa-copre-la-decisione). La versione del fascicolo CAB identifica le evidenze presentate alla seduta. Ogni applicazione mantiene il proprio numero di versione software.

## Contenuto del rilascio

Regia collega i rilasci al lavoro che contengono. Così risponde a domande che di solito richiedono un giro di email:
- che cosa è uscito con la versione 2.4?
- la richiesta DEM-12 è in produzione? Da quando?
- quali test sono passati per la change CHG0031245, e chi l'ha approvata?

Funziona con i commit che citano la chiave dell'elemento (per esempio `HL-12 corregge il calcolo`), letti dai connettori GitHub, GitLab e Gitea, e con i rilasci e i deploy che arrivano dalla pipeline o dall'API.

Serve al release manager, a chi governa le change, ai product owner e all'auditor.

Nel menu scegli **Rilasci**. Il [tutorial in due parti](guide/06-releases-security.md) mostra come arrivare alla pianificazione e alla certificazione. Se vedi soltanto alcune azioni, verifica i moduli attivi e il ruolo assegnato nell’organizzazione.

## Dal componente al collaudo

Con applicazione e change disponibili, il collegamento **Verifica UAT** apre i [cicli di test](test-management.md) della versione indicata sul componente. In un change con più applicazioni ripeti il controllo per ciascuna. Se manca il collegamento verifica i riferimenti del componente e cerca il ciclo in **Test → Cicli**.

Controlla la versione e le revisioni dei casi prima di leggere la certificazione. Un’anteprima segue gli esiti correnti. Una certificazione già generata conserva la propria versione. Dopo un nuovo collaudo controlla la nuova anteprima e genera una nuova certificazione se necessario.

## Dalla pianificazione alla consegna

1. In **Rilasci → Pianificazione** apri un piano o crealo con la versione che invierà la pipeline. Nel dettaglio puoi assegnare un nome leggibile senza cambiare la versione tecnica. Un change può coordinare più rilasci.
2. Scegli **Rilascio previsto** creando il lavoro oppure dalla scheda di un elemento. Da backlog e board apri la stessa voce per filtrare le schede caricate, selezionarne più di una o trascinarle su un piano aperto. Il trascinamento verso un piano aggiunge un collegamento. Per spostare gli elementi filtra per il piano di origine e scegli la destinazione. Ogni operazione tratta fino a 100 elementi insieme.
3. Il responsabile può consolidare il perimetro e rinviare gli incompleti. Il consolidamento conserva il riferimento iniziale. Per variare il piano consolidato servono il ruolo di gestione e un motivo. La scheda conserva gli elementi rimossi e le relative motivazioni.
4. Verifica nella scheda della versione il lavoro terminato, l'inclusione dichiarata, gli esiti di test disponibili e gli ambienti con l'installazione corrente. I test contati verificano direttamente l'elemento e appartengono alla medesima applicazione e versione. L'assenza di prove non indica successo.

Il messaggio di rilascio `regia.devsecops/v1` accetta la proprietà opzionale `"included_keys": ["WEB-23", "WEB-41"]` con al massimo 500 chiavi. Inviarla solo quando la distinta è completa. Una lista vuota indica che nessun elemento è dichiarato incluso. Senza questa proprietà, i commit nell'intervallo sono indizi da verificare. Per consegne manuali il responsabile può attestare un'inclusione indicando il riscontro. L'attestazione resta legata all'impronta di quella dichiarazione di rilascio.

## Chi crea un rilascio e da dove
- **Dalla pipeline:** la pipeline di rilascio dichiara il deploy con un token del ruolo «Pipeline» ([guida](devsecops-api.md)). Il rilascio compare con la distinta dichiarata, quando disponibile. Le chiavi nei commit suggeriscono quali elementi verificare.
- **Dalla pagina Rilasci:** chi ha il ruolo **Release manager** pianifica il rilascio prima che arrivi. Indica la versione (o un nome), l'applicazione o lo spazio del team, il change o la richiesta, l'ambiente (di solito la produzione) e la data prevista. Con la sola richiesta, il numero del change è la chiave della richiesta.
- **Dalla scheda del change:** vedi [Pianificare dal change](#pianificare-dal-change).
- **L'aggancio:** quando la pipeline dichiara la stessa versione, nello stesso ambiente e per la stessa applicazione, il rilascio si aggancia a quello pianificato. Prende il change del piano, se la pipeline non ne indica uno, e tiene gli elementi aggiunti a mano. Il gate di rilascio legge anche il change del rilascio pianificato.
- **Annullare:** un rilascio pianificato e non ancora arrivato si annulla con un motivo.

### Portare avanti un rilascio pianificato
In cima alla pagina di un rilascio pianificato c'è il riquadro **Prossimo passo**. Dice in una frase che cosa manca, chi lo fa e con quale pulsante. Mostra il primo passo che manca, in quest'ordine:

1. **Manca il change o la richiesta.** Il release manager usa **Scegli il change**. Chi non ha il ruolo legge chi glielo può concedere.
2. **Il change non è autorizzato.** Il riquadro dice in che fase è il change (CHG-n) e chi lo porta avanti: il change manager o, se l'autorizzazione è già chiesta, chi deve decidere. **Apri il change** porta alla sua scheda. Il passo vale per i change che hanno una scheda in Regia: un numero esterno o la chiave di una richiesta li verifica il gate al momento del rilascio.
3. **Si aspetta la versione.** Il riquadro dice quale versione e in quale ambiente. Il rilascio avanza da solo quando la pipeline la dichiara. Dove non c'è una pipeline, il release manager usa **Registra a mano**.
4. **Il rilascio è arrivato.** **Prepara la certificazione** apre la certificazione del change.

### Verificare le destinazioni del rilascio

In **Rilasci → In esecuzione** leggi il contatore del gate accanto allo stato di installazione, anche quando il rilascio è chiuso. Regia verifica separatamente ogni combinazione di change, servizio, versione e ambiente dichiarato dalla pipeline. Se manca la destinazione, per l’anteprima cerca il primo ambiente di produzione con regole. Gli elementi ancora attesi dal piano e privi di una versione arrivata dalla pipeline restano nella tabella del piano.

| Indicazione | Cosa fare |
| --- | --- |
| **In verifica** | Attendi le risposte. Un esito parziale può già contenere un blocco. |
| **Verifica non disponibile** | Apri il rilascio per vedere quali destinazioni mancano. Usa **Riprova la verifica** per richiedere di nuovo i lotti in errore. Se manca l’applicazione o la versione, completa il collegamento o i dati della pipeline. |
| **Senza regole attive** | Verifica con chi configura il gate se la destinazione dovrebbe avere regole. Questa destinazione resta fuori dal numero delle verifiche eseguite. |
| **Senza decisione registrata** | La versione è già installata. Controlla se la pipeline ha richiesto il gate per il change, il servizio, la versione e l’ambiente visualizzati. |
| **Bloccato dal gate** o **Con avvisi** | Apri il rilascio e leggi i motivi per la versione e l’ambiente interessati. Per le installazioni concluse controlla la decisione registrata o l’eventuale assenza di una decisione. |

Per esempio, se la versione 1.0 è già installata in prod-a e deve ancora arrivare in prod-b, il pannello mostra la decisione storica per prod-a e l’anteprima per prod-b. Un blocco su prod-b rimane visibile anche se altre verifiche sono in corso. Il pannello divide automaticamente più di 60 verifiche in lotti. La consultazione e la riprova lasciano invariate autorizzazioni e decisioni della pipeline.

### Leggere il gate di un rilascio pianificato

**Gate prima del rilascio** mostra l’effetto delle regole correnti sulla versione prevista per l’ambiente. Un avviso permette di procedere e lascia visibili i motivi. Per sapere se la versione è già installata, verifica lo stato del rilascio. Per le installazioni Regia distingue la decisione registrata al momento del rilascio dai dati mancanti.

Se il numero del change coincide con il codice della richiesta, il prossimo passo e le note mostrano la chiave della scheda del change quando disponibile. Il collegamento alla certificazione continua a usare il numero registrato.

### Modificare un rilascio pianificato
Finché un rilascio è «Pianificato», il release manager lo cambia sul posto con **Modifica**: versione, data prevista, change o richiesta. Non serve annullarlo e pianificarlo di nuovo.
- **Change e richiesta:** vuoti tutti e due, il rilascio resta senza change.
- **La versione nuova** può essere già arrivata dalla pipeline: in quel caso il rilascio si aggancia subito.
- **Il registro di audit** conserva ogni modifica, con il valore di prima e quello nuovo («Rilascio pianificato modificato»).
- **Un rilascio di più applicazioni** si cambia con **Modifica il rilascio** dell'asset, che sposta la data e il change per tutte.

### Pianificare dal change
Nella scheda di un change (CHG-n), il blocco dei rilasci elenca i rilasci già pianificati o arrivati per quel change. Ogni riga porta alla pagina del rilascio.

Chi ha il ruolo **Release manager** trova anche **Pianifica il rilascio**:
- il change è già scritto;
- le applicazioni toccate dal change sono proposte, oppure se ne cerca un'altra;
- si indicano la versione, la data prevista e l'ambiente (di solito la produzione).

### Registrare a mano un rilascio pianificato
Non tutte le applicazioni hanno una pipeline: un prodotto installato dal fornitore, per esempio. In questi casi il release manager registra che la versione pianificata è uscita con **Registra a mano**, dal riquadro Prossimo passo.
- **Che cosa si scrive:** data e ora di uscita (di solito adesso) e un **motivo**, obbligatorio. Se l'applicazione ha più servizi, si sceglie quale è uscito. Senza servizi, Regia ne crea uno con il codice dell'applicazione, come farebbe la pipeline al primo rilascio.
- **La stessa strada della pipeline:** la registrazione chiede il gate dell'ambiente e la decisione resta nel gate. Poi il rilascio entra come se l'avesse dichiarato la pipeline, con il deploy, e si aggancia al piano. Non crea altro.
- **Gate rosso:** la registrazione è rifiutata e la pagina mostra i motivi del gate. Vale un override già approvato, come per la pipeline. Chi amministra l'organizzazione può andare avanti d'ufficio, con una motivazione che resta nella storia dell'applicazione.
- **Resta scritto:** «dichiarato a mano da … il …: motivo» compare nella pagina del rilascio, nell'elenco dei rilasci, nella certificazione e nelle note di rilascio. Il registro di audit ha la voce «Rilascio dichiarato a mano, senza pipeline», con il motivo.
- **Non aggira la pipeline:** se l'applicazione ha già ricevuto rilasci da una pipeline, il modulo lo dice prima di registrare.
- **Serve l'applicazione:** un rilascio pianificato con il solo spazio del team non si registra a mano. Va annullato e pianificato con l'applicazione.

### Più applicazioni con un solo change
Se un change comprende più applicazioni, non servono tanti rilasci separati. In **Pianifica un rilascio** scegli **Più applicazioni di un asset**, oppure parti dalla scheda dell'asset.

1. Scegli l'asset. Regia elenca le sue applicazioni, con la versione che gira nell'ambiente e quella pronta. Un'applicazione con più servizi ha una riga per servizio, perché ognuno ha la sua versione.
2. Lascia la spunta a ciò che esce e controlla la versione. Regia spunta da sola le applicazioni con una versione pronta; quelle condivise con altri asset le aggiungi tu.
3. Scrivi un solo numero di change (o scegli la richiesta) e una sola data.

In **Rilasci e certificazioni** è un rilascio solo. Dice che cosa è pronto, che cosa è atteso e che cosa resta fuori di proposito.

- **La pipeline non cambia:** può mandare il numero di change o solo la versione prevista. Se arriva con il change ma con una versione diversa, il rilascio segna quale era prevista. Una versione già installata non risulta mancante, anche se nessuno ne ha dichiarato il rilascio.
- **Modifica il rilascio** sposta la data per tutte, cambia le versioni, aggiunge o toglie applicazioni. Ciò che è già arrivato dalla pipeline non si tocca.
- **Annulla questo rilascio**, con un motivo: ciò che non è ancora arrivato non è più atteso.
- **La certificazione** è una, quella del change.

## Pubblicata non vuol dire installata
Una versione può esistere senza girare da nessuna parte: è il caso di una Release su GitHub, GitLab o Gitea che non dice l'ambiente. Regia la tiene come **pubblicata** e non inventa un deploy.
- **Dove gira** lo dicono i deploy, oppure i rilasci che dichiarano l'ambiente. La stessa versione può girare in più ambienti.
- **Nella pagina Rilasci** lo stato è «Pubblicato». Accanto vedi gli ambienti dove la versione gira adesso, oppure «non risulta installata».
- **In DevSecOps → Dettagli tecnici → Ambienti** una versione che non gira da nessuna parte sta in fondo, tra quelle che non risultano installate.
- **Le vulnerabilità** si seguono sulla versione in produzione. Se non c'è, su quella dell'ambiente più vicino alla produzione; se non gira da nessuna parte, sull'ultima pubblicata.
- **Se le tue Release vanno sempre in un ambiente**, scrivilo nella configurazione del connettore, nel campo dell'ambiente dei rilasci.

## Le installazioni
Un'**installazione** è un servizio in un ambiente: Regia in prod, Regia in demo. Stanno nella scheda **Servizi e rilasci** dell'applicazione, accanto alle **Versioni** (che cosa è stato pubblicato, e dove gira).

Tutte insieme sono in **DevSecOps → Dettagli tecnici → Ambienti → Indirizzi e installazioni**: applicazione, ambiente, versione, indirizzo ed esposizione. Si cercano per nome, indirizzo o versione e si filtrano per ambiente, esposizione, piattaforma, team e origine. Indirizzo, esposizione e piattaforma si completano da lì; per aggiungerne una o dismetterla si apre l'applicazione.

- **Nascono dai deploy.** Se nessuna pipeline li dichiara, il release manager le scrive con **Aggiungi un'installazione**: servizio, ambiente e versione.
- **Indirizzo, esposizione e nota** si cambiano con **Modifica**. Un servizio con un'installazione su Internet ha scadenze più corte per le sue vulnerabilità, come un'applicazione segnata esposta; fanno eccezione i problemi che una protezione ferma.
- **Più indirizzi:** ognuno dice chi lo raggiunge. Per l'installazione conta il più aperto.
- **Dove gira** è la piattaforma, scelta da un elenco. Come si usa per dare la precedenza ai problemi: [Che cosa si raggiunge da Internet](security-posture.md#che-cosa-si-raggiunge-da-internet).
- **Change e approvazione** sono quelli del deploy che ha portato la versione. Se il deploy non li dichiara, valgono quelli del rilascio.
- **Qui non gira più** dismette l'installazione, con un motivo. La versione esce dai numeri di quell'ambiente e la storia resta. Se arriva un deploy nuovo, l'installazione torna attiva da sola. Per smettere di seguire del tutto un servizio, archivialo in Configurazione → DevSecOps.
- **Ambiente ignorato:** l'installazione si vede nella scheda e nell'elenco, ma non entra nella matrice né nei numeri.

### Lo stesso prodotto in più posti
Un software di terze parti installato su più macchine è **un'applicazione con più servizi**, uno per copia: ogni copia ha la sua versione, la sua installazione e le sue analisi.
- **Dall'inventario:** dai lo stesso `application` a più servizi.
- **Se esistono già come applicazioni separate:** apri quella da tenere e usa **Riunisci altre copie di questo prodotto**. Regia mostra prima quali servizi passano. Serve il permesso di configurare il DevSecOps.
- **Le altre applicazioni** risultano riunite e rimandano a questa. La loro storia resta, e gli invii successivi non le separano di nuovo.
- **Le eccezioni** seguono i servizi. **Le dichiarazioni «non ci riguarda»** delle applicazioni riunite no: valgono per un'applicazione intera, e nessuno le ha valutate per le altre copie. Quelle del prodotto che resta valgono anche per i servizi arrivati. L'anteprima dice quante sono.
- **Per tornare indietro** riassocia il servizio in Configurazione → DevSecOps: l'applicazione torna in esercizio.

La pagina **Rilasci e certificazioni** (`/releases`) mostra i rilasci in corso, uno per change, divisi per chi deve muoversi: vedi [DevSecOps: i pannelli](devsecops.md#rilasci-e-certificazioni). Da **Tutti i rilasci, con i filtri** si apre l'elenco completo dei rilasci della pipeline e di quelli pianificati, che si filtrano per change o richiesta, per ambiente e per stato: pianificato, pubblicato, rilasciato, in produzione, annullato. Premendo l'intestazione si ordina per applicazione, stato, data o elementi a mano; alla terza pressione torna l'ordine di partenza.

## Il ruolo Release manager
È un ruolo di sistema con tre permessi: leggere gli elementi, commentare e **Gestire i rilasci** (`release.manage`). Con questi può:
- pianificare, modificare e annullare i rilasci, anche dalla scheda del change;
- registrare a mano un rilascio pianificato, dove non c'è una pipeline;
- aggiungere e togliere a mano gli elementi di un rilascio;
- collegare un change a una richiesta;
- generare la certificazione.

Non ha i permessi della pipeline: non dichiara rilasci, deploy o build con l'API. L'unica eccezione è la registrazione a mano di un rilascio pianificato, che passa comunque dal gate. Lo concede l'amministratore in Configurazione → Persone. A chi non ha il ruolo, le pagine mostrano i pulsanti disattivati, con il motivo e il nome di chi può concederlo.

## La pagina del rilascio
Si apre dalla pagina Rilasci e certificazioni o dal blocco «Codice» di un elemento.

- **La prima riga** dice se la versione si può installare e, se no, per quale regola del gate. Di una versione già installata dice dove gira, da quando e che cosa aveva risposto il gate. Se un'altra versione l'ha sostituita, dice quale.
- **Da dove arriva**, in fondo: l'ambiente e la data, l'esecuzione della pipeline e la pull request. Indica anche di chi era il token che l'ha inviato a Regia, le approvazioni dichiarate dalla pipeline e il link al change in ServiceNow, se il connettore è attivo. Se il rilascio era stato pianificato, dice anche da chi.
- **Elementi aggiunti a mano:** il release manager cerca l'elemento per nome e scrive perché entra nel rilascio. Accanto all'elemento resta scritto «aggiunto a mano da…», con la data e il motivo. Anche per toglierlo serve un motivo. Le due azioni finiscono nel registro di audit. Gli elementi aggiunti a mano entrano nella certificazione come quelli dei commit.

![La pagina di un rilascio: gli elementi contenuti divisi in novità e correzioni, e sotto le note di rilascio pronte da copiare](img/release.webp)

- **Contenuto previsto** raccoglie gli elementi del piano. Confronta il lavoro terminato con la prova di inclusione riportata sulla consegna. Per i commit del servizio nella finestra di rilascio puoi vedere se il lavoro è proseguito.
- **Riservatezza:** chi non può leggere un elemento non lo vede. Sa solo che ce ne sono altri.
- **Gruppi:** novità (story, epic, richieste, requisiti…), correzioni (bug, incidenti, vulnerabilità…) e altro.

### Come leggere la prova di inclusione

| Stato | Come interpretarlo |
|---|---|
| Incluso dalla pipeline | La distinta della consegna cita la chiave |
| Confermato a mano | Il responsabile ha attestato l’inclusione. Verifica autore e motivazione |
| Commit da verificare | C’è un commit nell’intervallo e manca la distinta completa. Controlla il pacchetto |
| Assente dal pacchetto | La chiave manca dalla distinta dichiarata. Verifica se l’elemento va rinviato |
| Da verificare | Non c’è ancora una prova sufficiente |

Per il passaggio dalla pianificazione al collaudo vedi la [ricerca per versione](guide/06-releases-security.md) e i [dettagli tecnici](development/element-commits.md).

## Note di rilascio
Dalla pagina del rilascio, **Note di rilascio** prepara un testo in Markdown con gli elementi divisi per gruppo, nella tua lingua. Si copia o si scarica in `.md`. Per i piani è un'anteprima. Per i rilasci dichiarati le note contengono solo le inclusioni esplicite o confermate a mano e indicano il numero degli elementi esclusi. La certificazione conserva anche il lavoro previsto e le correlazioni, con il loro stato di verifica.

Con l'AI accesa e la funzione Bozze attiva, **Riscrivi per il business** propone una versione per chi non è tecnico. È una proposta: la copi, la scarichi o la scarti, e non si salva da sola. L'AI legge solo gli elementi che puoi vedere tu.

## «In produzione dal…»
Un elemento è in produzione quando l'ultimo commit su ogni servizio che tocca è uscito con un rilascio di produzione riuscito. La data è quella del rilascio più recente.
- **Story:** nel blocco «Codice» della scheda.
- **Epic:** nella sezione del lavoro, con quante story sono già in produzione.
- **Richieste e impatti:** nella riga «Il lavoro» del pannello Percorso. La percentuale conta solo gli elementi che hanno codice: una story di sola analisi non tiene la richiesta sotto il 100%.

## Chiusura con le parole chiave
Un commit o una pull request unita con `fixes HL-12` (oppure `closes`, `resolves` e varianti) chiude l'elemento, passando per il suo processo come farebbe una persona.
- È **spenta per default**: si accende in Configurazione → DevSecOps → Rilasci, per tutta l'organizzazione o spazio per spazio.
- Chiude solo se c'è un unico passaggio possibile verso una fase chiusa, e se guardie e campi obbligatori lo permettono. Altrimenti la storia dell'elemento dice perché non l'ha chiuso, e nulla si blocca.
- Una rilettura dei commit non richiude un elemento riaperto a mano.

## Certificazione del rilascio
Un documento di una pagina per ogni numero di change, a un indirizzo fisso da incollare nella change: `/change/<numero>/certification`. Il PDF si ottiene dalla stampa del browser.

![La certificazione del rilascio di una change: approvazione da ServiceNow, versioni rilasciate, test della pipeline e di ALM con il difetto aperto](img/certification.webp)

Le sezioni si scelgono e si ordinano in Configurazione → DevSecOps → Rilasci:
- la change e la richiesta collegata, con stato, approvazione, tipo e finestre lette da **ServiceNow** se il connettore è attivo ([guida](devsecops-servicenow.md));
- i rilasci della change e gli elementi che contengono;
- i test: quelli della pipeline, i test set di **ALM/Quality Center** e i cicli della **gestione dei test di Regia**, con i difetti aperti ([ALM](devsecops-alm.md), [gestione dei test](test-management.md)). Quali contano lo decide lo strumento dei test scelto;
- Sonar, le vulnerabilità al momento del rilascio, la decisione del gate e le approvazioni dichiarate.

**Genera la certificazione** congela i dati in una versione numerata, con impronta SHA-256 e autore. Le versioni precedenti restano consultabili. La genera il release manager o chi configura il DevSecOps. Serve almeno un rilascio, arrivato dalla pipeline o pianificato. Se nel rilascio non ci sono elementi, o il change non ha una richiesta, Regia chiede conferma prima di generare. Se nel Gate di rilascio un controllo è collegato alla certificazione o ai test, la generazione crea anche l'evidenza automatica per la conformità.

Dettagli tecnici: [development/element-commits.md](development/element-commits.md).

## Condividere il piano e verificare una sostituzione

In **Rilasci → Pianificazione** cerca nome, versione, ambiente, change o chiave di lavoro. Apri **Contenuto e dipendenze** e copia l'indirizzo. I parametri `vista=pianificazione`, `filtro` e `piano` riaprono il piano filtrato e la stessa anteprima, nei limiti dei permessi di chi legge.

- **Previsti dal piano** mostra il perimetro di lavoro deciso in pianificazione.
- **Inclusione confermata** richiede la distinta della pipeline o un'attestazione valida per la dichiarazione ricevuta. Le due colonne possono contenere la stessa chiave.
- **Esclusi o rimossi** comprende le assenze da una distinta completa e gli elementi tolti dal piano. L'assenza del collegamento lascia l'inclusione da verificare.
- Verifica le dipendenze ancora aperte, la finestra e i conflitti segnalati. Dall'anteprima puoi aprire il [fascicolo CAB](change.md) se il change è collegato e la funzione è attiva.

Nel pannello dei rilasci leggi separatamente lo storico dell'arrivo, la versione oggi in esercizio e la verifica per una nuova installazione. Esempio con due componenti di CHG-6, gateway 3.10.0 e polizze 7.6.0. Se dopo un arrivo riuscito di gateway 3.10.0 la produzione riporta 3.9.0, una versione su due è ancora in esercizio. Il gateway risulta sostituito. Occorre la causale del change prima di parlare di rollback.

Verifica il nuovo artefatto anche quando il tag è rimasto uguale. I confronti usano digest o commit se disponibili. Le prove precedenti restano consultabili. Prima di una nuova installazione riesamina test, UAT e attestazioni per l'artefatto da distribuire. I risultati esterni mostrati come superati nel pannello devono riguardare lo stesso change, applicazione e versione. La decisione di autorizzazione segue la politica di gate configurata.

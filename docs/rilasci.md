# Rilasci, note di rilascio e certificazione

Regia collega i rilasci al lavoro che contengono. Così risponde a domande che di solito richiedono un giro di email:
- che cosa è uscito con la versione 2.4?
- la richiesta DEM-12 è in produzione? Da quando?
- quali test sono passati per la change CHG0031245, e chi l'ha approvata?

Funziona con i commit che citano la chiave dell'elemento (per esempio `HL-12 corregge il calcolo`), letti dai connettori GitHub, GitLab e Gitea, e con i rilasci e i deploy che arrivano dalla pipeline o dall'API.

Serve al release manager, a chi governa le change, ai product owner e all'auditor.

## Chi crea un rilascio e da dove
- **Dalla pipeline:** la pipeline di rilascio dichiara il deploy con un token del ruolo «Pipeline» ([guida](devsecops-api.md)). Il rilascio compare da solo, con gli elementi citati nei commit.
- **Dalla pagina Rilasci:** chi ha il ruolo **Release manager** pianifica il rilascio prima che arrivi. Indica la versione (o un nome), l'applicazione o lo spazio del team, il change o la richiesta, l'ambiente (di solito la produzione) e la data prevista. Con la sola richiesta, il numero del change è la chiave della richiesta.
- **L'aggancio:** quando la pipeline dichiara la stessa versione, nello stesso ambiente e per la stessa applicazione, il rilascio si aggancia a quello pianificato. Prende il change del piano, se la pipeline non ne indica uno, e tiene gli elementi aggiunti a mano. Il gate di rilascio legge anche il change del rilascio pianificato.
- **Annullare:** un rilascio pianificato e non ancora arrivato si annulla con un motivo. Per cambiare il change o la data, annullalo e pianificalo di nuovo.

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
- **In DevSecOps → Ambienti** una versione che non gira da nessuna parte sta in fondo, tra quelle che non risultano installate.
- **Le vulnerabilità** si seguono sulla versione in produzione. Se non c'è, su quella dell'ambiente più vicino alla produzione; se non gira da nessuna parte, sull'ultima pubblicata.
- **Se le tue Release vanno sempre in un ambiente**, scrivilo nella configurazione del connettore, nel campo dell'ambiente dei rilasci.

## Le installazioni
Un'**installazione** è un servizio in un ambiente: Regia in prod, Regia in demo. Stanno nella scheda **Servizi e rilasci** dell'applicazione, accanto alle **Versioni** (che cosa è stato pubblicato, e dove gira).

Tutte insieme sono in **DevSecOps → Ambienti → Indirizzi e installazioni**: applicazione, ambiente, versione, indirizzo ed esposizione. Si cercano per nome, indirizzo o versione e si filtrano per ambiente, esposizione, team e origine. Indirizzo ed esposizione si completano da lì; per aggiungerne una o dismetterla si apre l'applicazione.

- **Nascono dai deploy.** Se nessuna pipeline li dichiara, il release manager le scrive con **Aggiungi un'installazione**: servizio, ambiente e versione.
- **Indirizzo, esposizione e nota** si cambiano con **Modifica**. Un servizio con un'installazione su Internet ha scadenze più corte per le sue vulnerabilità, come un'applicazione segnata esposta.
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

La pagina **Rilasci e certificazioni** (`/rilasci`) mostra i rilasci in corso, uno per change, con che cosa manca: vedi [DevSecOps: i pannelli](devsecops.md#rilasci-e-certificazioni). Da **Tutti i rilasci, con i filtri** si apre l'elenco completo dei rilasci della pipeline e di quelli pianificati, che si filtrano per change o richiesta, per ambiente e per stato: pianificato, pubblicato, rilasciato, in produzione, annullato.

## Il ruolo Release manager
È un ruolo di sistema con tre permessi: leggere gli elementi, commentare e **Gestire i rilasci** (`release.manage`). Con questi può:
- pianificare e annullare i rilasci;
- aggiungere e togliere a mano gli elementi di un rilascio;
- collegare un change a una richiesta;
- generare la certificazione.

Non ha i permessi della pipeline: non dichiara rilasci, deploy o build. Lo concede l'amministratore in Configurazione → Persone. A chi non ha il ruolo, le pagine mostrano i pulsanti disattivati, con il motivo e il nome di chi può concederlo.

## La pagina del rilascio
Si apre dalla pagina Rilasci e certificazioni o dal blocco «Codice» di un elemento.

- **Da dove arriva:** l'ambiente e la data, l'esecuzione della pipeline e la pull request. Indica anche di chi era il token che l'ha inviato a Regia, le approvazioni dichiarate dalla pipeline e il link al change in ServiceNow, se il connettore è attivo. Se il rilascio era stato pianificato, dice anche da chi.
- **Elementi aggiunti a mano:** il release manager cerca l'elemento per nome e scrive perché entra nel rilascio. Accanto all'elemento resta scritto «aggiunto a mano da…», con la data e il motivo. Anche per toglierlo serve un motivo. Le due azioni finiscono nel registro di audit. Gli elementi aggiunti a mano entrano nella certificazione come quelli dei commit.

![La pagina di un rilascio: gli elementi contenuti divisi in novità e correzioni, e sotto le note di rilascio pronte da copiare](img/rilascio.webp)

- **Cosa contiene:** gli elementi che hanno commit su quel servizio fra il rilascio precedente in quell'ambiente e questo. Per ognuno vedi tipo, fase e numero di commit, e se il lavoro continua dopo il rilascio.
- **Riservatezza:** chi non può leggere un elemento non lo vede. Sa solo che ce ne sono altri.
- **Gruppi:** novità (story, epic, richieste, requisiti…), correzioni (bug, incidenti, vulnerabilità…) e altro.

## Note di rilascio
Dalla pagina del rilascio, **Note di rilascio** prepara un testo in Markdown con gli elementi divisi per gruppo, nella tua lingua. Si copia o si scarica in `.md`.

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
Un documento di una pagina per ogni numero di change, a un indirizzo fisso da incollare nella change: `/change/<numero>/certificazione`. Il PDF si ottiene dalla stampa del browser.

![La certificazione del rilascio di una change: approvazione da ServiceNow, versioni rilasciate, test della pipeline e di ALM con il difetto aperto](img/certificazione.webp)

Le sezioni si scelgono e si ordinano in Configurazione → DevSecOps → Rilasci:
- la change e la richiesta collegata, con stato, approvazione, tipo e finestre lette da **ServiceNow** se il connettore è attivo ([guida](devsecops-servicenow.md));
- i rilasci della change e gli elementi che contengono;
- i test: quelli della pipeline, i test set di **ALM/Quality Center** e i cicli della **gestione dei test di Regia**, con i difetti aperti ([ALM](devsecops-alm.md), [gestione dei test](test-management.md)). Quali contano lo decide lo strumento dei test scelto;
- Sonar, le vulnerabilità al momento del rilascio, la decisione del gate e le approvazioni dichiarate.

**Genera la certificazione** congela i dati in una versione numerata, con impronta SHA-256 e autore. Le versioni precedenti restano consultabili. La genera il release manager o chi configura il DevSecOps. Serve almeno un rilascio, arrivato dalla pipeline o pianificato. Se nel rilascio non ci sono elementi, o il change non ha una richiesta, Regia chiede conferma prima di generare. Se nel Gate di rilascio un controllo è collegato alla certificazione o ai test, la generazione crea anche l'evidenza automatica per la conformità.

Dettagli tecnici: [sviluppo/commit-elementi.md](sviluppo/commit-elementi.md).

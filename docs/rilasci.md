# Rilasci, note di rilascio e certificazione

Regia collega i rilasci al lavoro che contengono. Così risponde a domande che di solito richiedono un giro di email:
- che cosa è uscito con la versione 2.4?
- la richiesta DEM-12 è in produzione? Da quando?
- quali test sono passati per la change CHG0031245, e chi l'ha approvata?

Funziona con i commit che citano la chiave dell'elemento (per esempio `HL-12 corregge il calcolo`), letti dai connettori GitHub, GitLab e Gitea, e con i rilasci e i deploy che arrivano dalla pipeline o dall'API.

Serve al release manager, a chi governa le change, ai product owner e all'auditor.

## La pagina del rilascio
Si apre da DevSecOps → «Ultimi rilasci», o dal blocco «Codice» di un elemento.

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

**Genera la certificazione** congela i dati in una versione numerata, con impronta SHA-256 e autore. Le versioni precedenti restano consultabili. Se nel Gate di rilascio un controllo è collegato alla certificazione o ai test, la generazione crea anche l'evidenza automatica per la conformità.

Dettagli tecnici: [sviluppo/commit-elementi.md](sviluppo/commit-elementi.md).

# Gestione dei test

Regia può gestire i test da sola, al posto di ALM/Quality Center, oppure leggerli da ALM. Le due strade danno gli stessi numeri alla certificazione del rilascio, al gate e alle evidenze per l'audit.

| Strada | Quando | Guida |
|---|---|---|
| **ALM resta lo strumento dei test** | i QA lavorano in ALM; Regia legge test set, esiti e difetti | [ALM/Quality Center](devsecops-alm.md) |
| **Regia gestisce i test** | piano dei test, cicli ed esecuzione in Regia | questa pagina |

Il modulo si accende da **Configurazione → Moduli → Gestione dei test**; il modello di avvio banca/assicurazione lo accende già. Accenderlo lo prepara: il tipo «Caso di test», il suo processo, i ruoli «Responsabile dei test» e «Tester» e il collegamento «verifica».

## Piano dei test

Dove: **Lavoro → Test**.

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

## Cicli di test

Dove: **Lavoro → Test → Cicli**.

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

## Certificazione e gate

Un ciclo con il numero di change conta come un test set di ALM:
- nella **certificazione del rilascio**, sezione Test, compare una riga per ciclo con origine «Regia»;
- la regola del gate **Test del change** conta i suoi casi (falliti, bloccati, eseguiti) e i bug aperti;
- l'evidenza «Esito dei test del change» per l'audit nasce allo stesso modo.

Un change può avere insieme test set letti da ALM e cicli di Regia: si sommano.

## Permessi

| Permesso | Ruolo | Cosa permette |
|---|---|---|
| Scrivere i casi di test (`testing.write`) | Responsabile dei test | casi, passi, cartelle, cicli |
| Eseguire i test (`testing.execute`) | Responsabile dei test, Tester | esecuzione e bug dai passi |
| Configurare la gestione dei test (`testing.admin`) | Responsabile dei test | preparazione e scelta dello strumento dei test |

Leggere il piano richiede solo di leggere gli elementi. In uno spazio riservato valgono i ruoli sullo spazio, come per gli altri elementi.

## Provarlo

Con i dati di esempio (`scripts/dev-demo-data.sh`) il modulo è acceso e nello spazio **WEB** ci sono le cartelle «Area riservata» e «API» con alcuni casi, e il ciclo «Regressione area riservata 3.2» assegnato all'amministratore.

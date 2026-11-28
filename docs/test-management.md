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

## Permessi

| Permesso | Ruolo | Cosa permette |
|---|---|---|
| Scrivere i casi di test (`testing.write`) | Responsabile dei test | casi, passi, cartelle, cicli |
| Eseguire i test (`testing.execute`) | Responsabile dei test, Tester | esecuzione e bug dai passi |
| Configurare la gestione dei test (`testing.admin`) | Responsabile dei test | preparazione e scelta dello strumento dei test |

Leggere il piano richiede solo di leggere gli elementi. In uno spazio riservato valgono i ruoli sullo spazio, come per gli altri elementi.

## Provarlo

Con i dati di esempio (`scripts/dev-demo-data.sh`) il modulo è acceso e nello spazio **WEB** ci sono le cartelle «Area riservata» e «API» con alcuni casi.

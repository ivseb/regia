# Installazione, ritorno e più istanze

## Aggiornare dal pacchetto firmato

[deploy/install-signed.sh](../deploy/install-signed.sh) è un installatore per un **servizio già installato**. Distribuirlo con il nome `regia-installa` in un percorso fidato. Richiede Bash, OpenSSL 3 e gli strumenti di PostgreSQL usati da Regia. Conservare la chiave pubblica Ed25519 fuori dal pacchetto, in un percorso gestito da chi amministra la macchina.

Lo script è distribuito come sorgente nel repository. L'adozione è manuale. Un installatore privato già presente rimane invariato e va aggiornato a parte per ottenere lo stesso controllo.

L'installatore aggiorna soltanto l'eseguibile selezionato, `regia` oppure `regia-dev` se si specifica `REGIA_INSTALL_BINARY=regia-dev`. Lascia invariati script, unità di servizio e configurazione. Il file esistente deve essere un eseguibile regolare. Usare una cartella dedicata con accesso in scrittura riservato all'utente del servizio. Per installazioni con binari di proprietà di root integrare il controllo in una procedura di distribuzione con privilegi separati.

1. Sospendere le scritture e fermare tutte le repliche e i lavori sul database. Accertarsi che i percorsi e l'ambiente siano quelli del servizio, compresi gli URL per un Postgres esterno e l'eventuale file con la passphrase dei backup. Verificare che il disco abbia spazio per copie, archivio e ripristino.
2. Come utente del servizio, indicando percorsi assoluti, eseguire

   ```bash
   export REGIA_INSTALL_DIR=/opt/regia/bin
   export REGIA_DATA_DIR=/var/lib/regia
   export REGIA_BACKUP_DIR=/var/backups/regia
   regia-installa install /var/tmp/pacchetto /etc/regia/release.pub
   ```

3. Annotare e conservare al sicuro il percorso del backup indicato. L'installatore verifica la firma di `MANIFEST` con `MANIFEST.sig` e l'impronta SHA-256 del binario scelto. Prima di ogni sostituzione, anche se `REGIA_BACKUP_BEFORE_MIGRATE=false`, crea un backup con il binario in uso e lo verifica con il candidato tramite `restore --check`. Un errore interrompe il cambio. Il binario in uso rimane disponibile come `regia.previous`. Le copie sono in cartelle separate dai backup automatici, da gestire con i propri criteri di conservazione.
4. Eseguire `"$REGIA_INSTALL_DIR/regia" doctor`, poi `"$REGIA_INSTALL_DIR/regia" migrate` una sola volta sul database condiviso. Verificare di nuovo con `doctor`. Riavviare le repliche e controllare `/readyz` prima di riaprire il traffico. Lo script lascia il controllo dei servizi all'operatore.

Le installazioni contemporanee dello stesso binario sono escluse dalla cartella di blocco `.regia.updating`. Se il processo si interrompe bruscamente, verificare che sia terminato e controllare il binario e il backup prima di rimuovere il blocco residuo.

## Tornare al binario precedente

Fermare i servizi. Con lo stesso ambiente di installazione, `regia-installa rollback` salva lo stato corrente e verifica l'archivio con il binario precedente prima di sostituire l'eseguibile. Se il vecchio binario non conosce una migrazione, il ritorno diretto viene rifiutato.

Per recuperare lo stato **prima della migrazione**, ripristinare il backup annotato in una **destinazione nuova**. Le scritture effettuate dopo quel backup rimangono soltanto nel database aggiornato. Conservarlo e valutare come recuperarle prima di spostare il traffico. Esempio con Postgres incluso, a servizio fermo

```bash
export REGIA_DATA_DIR=/var/lib/regia-restored
"$REGIA_INSTALL_DIR/regia.previous" restore --in "$BACKUP_PRIMA_DELL_AGGIORNAMENTO"
regia-installa rollback
"$REGIA_INSTALL_DIR/regia" doctor
```

Per Postgres esterno predisporre anche un database vuoto e puntarvi `DATABASE_URL` e `REGIA_APP_DATABASE_URL` prima di `restore`. Aggiornare la configurazione dei servizi affinché usino la destinazione ripristinata e le chiavi corrispondenti. Prima di riaprire il traffico verificare avvio, accesso e lettura dei dati. Vedere anche [Backup, ripristino e chiavi](operations.md).

## Due processi sullo stesso database

- Le nuove richieste controllano le sessioni sul database. Una revoca vale su entrambe le repliche. Un flusso SSE già aperto non ripete l'autenticazione a ogni evento.
- I lavori sulle scadenze dei rischi, sulla revisione degli accessi e sugli avvisi di fine periodo del budget riservano il giro con un blocco PostgreSQL distinto per lavoro e organizzazione. Le altre repliche saltano il giro già in corso. Aggiornamento e avviso sono nella stessa transazione. Se la transazione viene annullata, il giro successivo ritrova la scadenza. Questa verifica riguarda gli avvisi nel database. Un arresto dopo la consegna esterna e prima della conferma può comunque causare un nuovo tentativo.
- Gli eventi SSE raggiungono i browser collegati al processo che ha ricevuto la modifica. Anche l'invalidazione della cache di cruscotto e roadmap è locale. Un'altra replica può servire una voce precedente fino alla sua scadenza, 60 secondi. L'affinità di sessione aiuta per le proprie modifiche. Per aggiornamenti immediati tra persone diverse usare una sola replica HTTP.
- Le importazioni manuali da ALM eseguono più transazioni. All'avvio una replica può riprendere anche un'importazione ancora in esecuzione su un'altra. Durante una migrazione ALM mantenere una sola istanza incaricata dell'importazione ed evitare riavvii delle altre che possano riprenderla.
- Lo stato OIDC viaggia in un cookie firmato. Se avvio e callback arrivano su processi diversi, devono avere la stessa chiave `keys/oidc-state.key` e la stessa configurazione OIDC. Condividere anche le altre chiavi applicative e garantire l'accesso agli stessi allegati.

## Prove riproducibili

Le prove usano cluster temporanei. In CI girano con Postgres 18.

```bash
go test -tags devtools -count=1 -run '^(TestTwoProcesses|TestBudgetEndOfPeriodAlerts)$' ./internal/itest
scripts/test-upgrade.sh "$(gh release view --json tagName --jq .tagName)"
scripts/test-install-signed.sh
```

La prova di aggiornamento usa la storia Git completa. Legge le migrazioni dell'ultima versione rilasciata, inserisce un'organizzazione e un membro sintetici e attraversa gli [accorpamenti](../migrations/README.md) con gli archivi SQL originali. Se si accorpa di nuovo, aggiungere in ordine l'ultimo commit prima dell'accorpamento in `scripts/test-upgrade.sh`. Verifica anche un database nuovo e richiede zero migrazioni al secondo avvio per entrambi i percorsi.

La prova dell'installatore genera una coppia di chiavi di prova e aggiunge una migrazione solo in una copia temporanea dei sorgenti. Verifica i rifiuti per firma e impronta errate e per backup impossibile. Dopo la migrazione verifica il rifiuto del ritorno diretto, ripristina in un secondo cluster e controlla che il binario precedente ritrovi l'organizzazione.

# Dal primo avvio al gruppo pilota

## Chi installa Regia

Avvia il servizio su una cartella dati nuova. Attendi che il server sia pronto. Se non ci sono account né organizzazioni, Regia mostra la creazione guidata sulla pagina di accesso. Su un’istanza già in uso entra con il tuo account. Per creare un’altra organizzazione usa **Gestisci organizzazioni** con un account abilitato.

1. Leggi `keys/setup.code` nella cartella dati da un terminale riservato. Con Docker usa `docker exec -it regia cat /data/keys/setup.code` se il contenitore si chiama `regia`.
2. Apri Regia in locale o tramite HTTPS. Inserisci il codice e il nome dell’organizzazione. Controlla l’identificativo proposto prima di confermare. L’identificativo è permanente. Scegli lingua e valuta di base.
3. Inserisci l’email e la password del primo amministratore. Questo account amministra anche l’istanza. Se l’istanza accetta solo l’accesso aziendale, usa l’email verificata del tuo account aziendale.
4. Conferma e accedi. La procedura non salta le regole di autenticazione. Verifica presto il secondo fattore e prepara un accesso di recupero secondo le regole dell’azienda.

Il codice è monouso e dura un’ora. Se scade a istanza ancora vuota, riavvia Regia e usa il nuovo codice. Dopo la creazione il codice non funziona più, anche se qualcuno conserva una copia. Se la pagina è rimasta aperta mentre un collega completava il setup, ricaricala.

## Chi amministra l’organizzazione

Apri **Configurazione → Inizia da qui → Guida**. Puoi tornare alla guida dopo aver consultato gli altri strumenti. Le risposte e il passo corrente sono condivisi tra gli amministratori della stessa organizzazione. Se un collega li ha modificati, ricarica prima di continuare. I singoli editor hanno il proprio salvataggio.

1. **Obiettivi**. Scegli settore, dimensione, livello e tipo di accesso. Puoi chiedere un perimetro suggerito o selezionare le attività una per una. Per la sola bacheca seleziona il lavoro dei team e togli il Demand. La continuità include la mappa delle applicazioni.
2. **Moduli**. Verifica quali sono già attivi. Attiva quelli mancanti se servono. La scelta vale per tutta l’organizzazione. Un modulo fuori dal pilota conserva il proprio stato. Prima di applicare un modello leggi cosa cambia nell’anteprima. Puoi anche proseguire con le impostazioni esistenti.
3. **Persone**. Configura gli accessi, invita i colleghi e crea o importa le unità aziendali. Gli incarichi richiedono persone attive. I gruppi distribuiscono permessi, mentre i team organizzano il lavoro. Controlla [Chi fa cosa](who-does-what.md) per scoprire quali azioni dipendono ancora dall’amministratore.
4. **Processi**. Rivedi calendario, portale, progetti, firme, soglie e strumenti delle aree scelte. Le conferme negli editor valgono subito secondo le normali regole di pubblicazione. Per sperimentare variazioni di processo usa l’ambiente di prova.
5. **Deleghe**. In **Gestisci deleghe** scegli un responsabile per un’area o per un singolo oggetto, poi premi **Assegna verifica**. Il referente trova l’incarico in Configurazione, apre l’area e invia per conferma. L’amministratore può verificarlo, riaprirlo o ritirarlo. Ritirare l’incarico lascia la delega in vigore. Revocare la delega elimina l’incarico. La conferma non pubblica proposte in attesa di approvazione.
6. **Collaudo**. Esegui i controlli, apri **Risolvi** per gli incarichi o i dati mancanti e ripeti la prova. Gli avvisi non impediscono di concludere. La chiusura archivia la guida e non cambia i permessi di accesso. Puoi riaprirla dalla scheda Passi e consultare gli eventi nel registro.

## Esempio di prova Demand

Aggiungi un’unità richiedente e due colleghi distinti per la richiesta e la sponsorizzazione. Scegli persone già abilitate. Verifica i membri del gruppo PMO e il quorum del comitato investimenti. Con la politica standard, una richiesta da 40.000 richiede lo sponsor, a 80.000 serve anche il PMO e a 300.000 interviene anche il comitato. Gli importi sono nella valuta di base. Se modifichi le regole, cambiano i destinatari calcolati.

Il collaudo crea una richiesta temporanea e prova il primo passaggio in avanti. Poi valuta le regole di firma per i tre importi. Gli amministratori non sono conteggiati per coprire i ruoli e le firme. Un processo personalizzato può richiedere campi o condizioni ulteriori. Controlla gli avvisi e riproduci il caso nell’ambiente di prova. Il registro conserva l’esito aggregato, senza creare una richiesta di produzione.

## Prima di estendere l’accesso

I controlli su posta, HTTPS e collegamenti leggono la configurazione. Il controllo dei backup cerca un archivio recente. Verifica la ricezione di un invito, l’accesso reale dei colleghi, i profili dei fornitori e il ripristino di un backup. Vedi [identità aziendale](corporate-identity.md), [simulazione utente](impersonate-user.md) e [gestione dell’istanza](operations.md).

## Partire dalle interviste

Si può scegliere [Discovery e Vision](guide/13-discovery.md) come primo modulo indipendente. Nella guida apri Discovery, abilita gli analisti e verifica insieme a loro gli inviti e la riservatezza delle fonti. Il collaudo segnala se mancano creatori abilitati. I suggerimenti AI sono facoltativi e richiedono un’autorizzazione separata. Attiva Demand e Progetti quando vuoi rendere operative le proposte.

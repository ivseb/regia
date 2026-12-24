# Dal primo avvio al gruppo pilota

## Chi installa Regia

Avvia il servizio su una cartella dati nuova. Attendi che il server sia pronto. Se non ci sono account né organizzazioni, Regia mostra la creazione guidata sulla pagina di accesso. Su un’istanza già in uso entra con il tuo account. Per creare un’altra organizzazione usa **Gestisci organizzazioni** con un account abilitato.

1. Leggi `keys/setup.code` nella cartella dati da un terminale riservato. Con Docker usa `docker exec -it regia cat /data/keys/setup.code` se il contenitore si chiama `regia`.
2. Apri Regia in locale o tramite HTTPS. Inserisci il codice e il nome dell’organizzazione. Controlla l’identificativo proposto prima di confermare. L’identificativo è permanente. Scegli lingua e valuta di base.
3. Inserisci l’email e la password del primo amministratore. Questo account amministra anche l’istanza. Se l’istanza accetta solo l’accesso aziendale, usa l’email verificata del tuo account aziendale.
4. Conferma e accedi. La procedura non salta le regole di autenticazione. Verifica presto il secondo fattore e prepara un accesso di recupero secondo le regole dell’azienda.

Il codice è monouso e dura un’ora. Se scade a istanza ancora vuota, riavvia Regia e usa il nuovo codice. Dopo la creazione il codice non funziona più, anche se qualcuno conserva una copia. Se la pagina è rimasta aperta mentre un collega completava il setup, ricaricala.

## Chi amministra l’organizzazione

Apri **Configurazione → Inizia da qui**. È una pagina sola: ci arrivi anche appena creata un'organizzazione.

**La prima volta chiede come volete lavorare.** Scegli la frase che vi somiglia di più:

- **Richieste, progetti e rilasci con controlli**: valutazioni, documenti, comitati e gate di rilascio, più severi dove l'applicazione conta di più. Vedi [il processo regolato](regulated-sdlc.md).
- **Richieste e progetti, in modo semplice**: la richiesta si approva con il suo budget e diventa un progetto. Decide lo sponsor: nessun comitato e nessun ufficio finché non li aggiungi tu.
- **Solo il lavoro di un team**: una board, senza richieste, budget o norme.
- **Come un'altra mia organizzazione**: compare se ne amministri già un'altra. Porta qui divisioni, team, tipi, campi, processi, comitati, regole, norme e parti del prodotto accese, al posto delle impostazioni di partenza. Non porta persone, permessi, richieste e progetti, budget, intelligenza artificiale e collegamenti esterni: quelli si impostano qui. I comitati e i team arrivano quindi senza le loro persone. L'organizzazione da cui copi non cambia. Si può fare solo finché qui non ci sono altre persone, lavoro o budget.

Se siete una banca o un'assicurazione, spunta la casella: si aggiungono DORA e NIS2. **Vedi che cosa si prepara** racconta come lavorerete, prima di scrivere qualcosa: il percorso di una richiesta, di un progetto e di un rilascio, chi approva, chi dà un parere e che cosa resta da completare. In fondo c'è l'elenco completo, per argomento. **Prepara l'organizzazione** conferma. Comitati e uffici proposti si rinominano, si cambiano e si archiviano. Con **Parto da vuoto** non si crea niente e fai tutto tu. Prima della scelta Regia non dà per scontato nessun comitato né ufficio.

**Da lì in poi c'è un solo elenco.** In alto, sotto **Adesso**, il prossimo passo, perché serve e il pulsante che ci porta. Sotto, tutti i passi con il loro stato, che Regia calcola da ciò che c'è davvero:

1. **Punto di partenza**. **Che cosa ha portato** mostra processi, comitati e norme arrivati con la scelta; un processo modificato si può riportare all'originale. Da lì si aggiunge anche un altro punto di partenza.
2. **Parti del prodotto accese**. Quelle spente spariscono da menu e ricerche.
3. **Aggiungi le persone**. È fatto quando c'è qualcuno oltre a te e nessun compito che ferma il lavoro è scoperto: vedi [Chi può fare che cosa](who-does-what.md).
4. **Reparti e team**: l'[organigramma](organization-chart.md), a mano o da un file.
5. **Chi dà i pareri**. Per privacy, sicurezza e gli altri pareri scegli il reparto che li dà, oppure **Da noi non serve**. Nessuno è nominato d'ufficio, nemmeno chi amministra.
6. **Chi approva e comitati**. Ogni comitato ha bisogno di almeno due persone.
7. **Budget dell'anno**. Serve un esercizio aperto.
8. **Norme**. I testi di partenza sono sintesi: il passo è fatto quando qualcuno li ha verificati.
9. **Codice e vulnerabilità**, se DevSecOps è acceso.
10. **Prova con una richiesta finta**, da fare per ultima.

Ciò che non vi serve si mette da parte con **Per ora va bene così** e si riprende quando volete. Se nei dati c'è qualcosa che non torna, per esempio un team senza persone, compare sotto il passo che lo riguarda con il collegamento per sistemarlo.

**Farsi aiutare.** In **Organizzazione → Chi può fare che cosa → Chi cura la configurazione** scegli un responsabile per un'area o per un singolo oggetto, poi premi **Assegna verifica**. Il referente trova l'incarico in Configurazione, apre l'area e invia per conferma; chi amministra lo conferma, lo riapre o lo ritira. Ritirare l'incarico lascia la delega in vigore; revocare la delega elimina l'incarico.

## Esempio di prova con una richiesta

Aggiungi un’unità richiedente e due colleghi distinti per la richiesta e la sponsorizzazione. Scegli persone già abilitate. Verifica i membri del gruppo PMO e il quorum del comitato investimenti. Se hai scelto «con controlli», una richiesta da 40.000 richiede lo sponsor, a 80.000 serve anche il PMO e a 300.000 interviene anche il comitato. Gli importi sono nella valuta di base. Se modifichi le regole, cambiano i destinatari calcolati.

La prova crea una richiesta temporanea e prova il primo passaggio in avanti. Poi valuta le regole di firma per i tre importi. Gli amministratori non sono conteggiati per coprire i ruoli e le firme. Un processo personalizzato può richiedere campi o condizioni ulteriori. Controlla gli avvisi e riproduci il caso nell’ambiente di prova. Il registro conserva l’esito aggregato, senza creare una richiesta di produzione.

## Prima di estendere l’accesso

I controlli su posta, HTTPS e collegamenti leggono la configurazione. Il controllo dei backup cerca un archivio recente. Verifica la ricezione di un invito, l’accesso reale dei colleghi, i profili dei fornitori e il ripristino di un backup. Vedi [identità aziendale](corporate-identity.md), [simulazione utente](impersonate-user.md) e [gestione dell’istanza](operations.md).

## Partire dalle interviste

Si può scegliere [Discovery](guide/13-discovery.md) come primo modulo indipendente. Accendi Discovery tra le parti del prodotto, abilita gli analisti e verifica insieme a loro gli inviti e la riservatezza delle fonti. La prova segnala se mancano creatori abilitati. I suggerimenti AI sono facoltativi e richiedono un’autorizzazione separata. Attiva Demand e Progetti quando vuoi rendere operative le proposte.

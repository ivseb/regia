# Rischi, incidenti e conformità

*Capitolo 8 · 12 minuti · per chi gestisce incidenti, rischi e conformità*

[![Guarda il video: Rischi, incidenti e conformità (3 min)](video/08-rischi-conformita.it.jpg)](video/08-rischi-conformita.it.mp4)

Dopo il rilascio dell'App mobile 3.2.0, i bonifici istantanei di Demo S.p.A. si sono fermati per 40 minuti. Una storia in tre mani: Stefano Longo, incident manager, classifica l'incidente e legge le scadenze delle notifiche. Federica Gatti, risk manager, registra il rischio che l'incidente ha rivelato. Laura Greco, compliance officer, segue il controllo che lo tiene sotto controllo, e Franco Bassi, l'auditor, legge la revisione degli accessi che ne dà prova.

## In questo capitolo

- Classificare un incidente e leggere l'orologio delle notifiche.
- Registrare un rischio, valutarlo e scegliere il trattamento.
- Collegare un controllo al rischio e trovarlo in Conformità.
- Leggere una revisione degli accessi chiusa e la sua evidenza.

## Prima di cominciare

- Rischi, incidenti e conformità sono moduli dell'organizzazione e devono essere accesi. Il menu mostra allora **Rischi e incidenti** e **Conformità**.
- I ruoli: **Incident manager** per gestire gli incidenti, **Risk manager** per il registro dei rischi, **Compliance officer** per i controlli. L'**Auditor** legge tutto senza cambiare nulla.
- Devono esistere le applicazioni nel catalogo (qui «App mobile clienti» e «Modulo pagamenti») e almeno un controllo in Conformità.
- Per la revisione degli accessi serve una campagna già chiusa: chi la gestisce la crea in **Configurazione → Persone e accessi**.
- I regimi normativi, come **DORA** e **NIS2**, si accendono in configurazione (**Rischi e incidenti → Configurazione**). Nell'organizzazione di esempio DORA è attivo, ed è quello che vedi nel video. Se il regime non è acceso, la classificazione non crea notifiche obbligatorie.

## L'incidente

1. Apri **Rischi e incidenti** e la scheda **Incidenti**. In alto compaiono le notifiche in scadenza, sotto l'elenco degli incidenti. Per un incidente nuovo premi **Segnala un incidente**: scrivi che cosa succede, quando è stato rilevato, la descrizione e le applicazioni impattate.
2. Apri l'incidente. Lo stato è «Rilevato»: nessuna classificazione, nessuna scadenza.
3. Nella scheda **Dettagli** leggi **Impatto e criteri**: durata e fermo, clienti coinvolti, perdita di dati, impatto economico, reputazione. Sono i numeri che le norme usano per decidere se l'incidente è grave. In fondo trovi le **Applicazioni e servizi impattati**, con il loro legame.
4. Premi **Classifica**. Regia applica i regimi accesi e mostra in **Classificazione normativa** quali criteri sono soddisfatti: qui DORA dà «grave», NIS2 «significativo».
5. In **Notifiche normative** compare ogni notifica con la sua scadenza. L'orologio parte dalla rilevazione, non dalla classificazione. Le notifiche successive aspettano la tappa precedente.
6. Premi **Apri la vista di crisi** per avere orologio, impatto sulle applicazioni, decisioni e bozza della notifica in una sola schermata, comoda anche dal telefono. Regia prepara la bozza ma non invia nulla: l'invio lo fai tu.

7. Dopo la classificazione, l'incidente va avanti con i suoi passi: **Prendi in carico**, **Segna come risolto**, poi la revisione dopo l'evento (postmortem) e la chiusura. Nella scheda **Dettagli** trovi la cronologia, il postmortem e le azioni correttive.
8. Se un incidente rivela un nodo strutturale, come qui un solo fornitore che regge tutto, nasce un rischio. È il passo successivo.

## Il rischio

1. Federica apre la scheda **Rischi** e preme **Nuovo rischio ICT**.
2. Scrive il **Rischio** (il titolo) e la **Descrizione**. Sceglie la **Probabilità inerente** e l'**Impatto inerente**: il rischio prima di ogni controllo. Qui 4 per 4, cioè 16 su 25.
3. Sceglie l'**Applicazione esposta**, il Modulo pagamenti, e preme **Crea il rischio**. Il registro lo mette sopra la soglia d'attenzione.
4. Apre il rischio e, nella scheda **Dettagli**, **Valuta e tratta**. Indica la probabilità e l'impatto **residui** (ciò che resta con i controlli attivi) e il **Trattamento**: mitigare, trasferire, evitare o accettare. Per mitigare scrive il **Piano di trattamento** e una **Scadenza del trattamento**. Poi **Salva**.
5. In **Esposti al rischio**, il campo «Applicazione, asset, fornitore o controllo da collegare» lega al rischio il controllo che lo tratta. Lo vedi sotto **Controlli di trattamento**; **Scollega** lo toglie.

## Chi decide che cosa

- **Stefano** decide la classificazione e le notifiche da preparare.
- **Federica** decide come trattare il rischio e propone l'accettazione di ciò che resta.
- **Laura** decide quali controlli sostengono le norme e quali evidenze mancano.
- **Franco** non decide: legge, e può seguire ogni esito fino alla sua evidenza.
- Il **titolare del rischio** è una persona precisa: il rischio ha un responsabile che risponde della scadenza.

## Il controllo e la revisione degli accessi

1. Laura apre **Conformità** e la scheda **Controlli**. Ogni controllo mostra responsabile, frequenza, efficacia, norme collegate, evidenze valide e requisiti scoperti.
2. Apre il controllo di continuità delle funzioni critiche: nella scheda **Conformità** vede responsabile, frequenza e le evidenze che lo sostengono.
3. Franco, l'auditor, apre **Configurazione → Persone e accessi → Revisione degli accessi**. L'elenco delle campagne mostra stato e avanzamento.
4. Apre la campagna «Revisione accessi Q4»: ogni voce è stata confermata o revocata. Alla chiusura l'esito è diventato un'evidenza di conformità: il suo codice, per esempio EVI-12, è un link.

## Se qualcosa non torna

- **Non compaiono notifiche dopo «Classifica».** Probabilmente nessun regime è acceso, oppure i criteri non sono soddisfatti: leggi la **Classificazione normativa**, che dice quali criteri sono verdi.
- **Un'applicazione impattata manca.** Collegala dall'incidente con «Applicazione, asset o rischio da collegare»: la lista è quella del catalogo.
- **Il rischio non compare nel registro.** Il filtro di fase mostra di solito solo i rischi aperti: cambialo se cerchi un rischio chiuso o accettato.
- **Non trovi il controllo da collegare.** Scrivi il codice (per esempio GRC-6) nella ricerca del campo. Se non esiste, il Compliance officer lo crea con **Nuovo controllo**.
- **La campagna non si vede.** Solo l'amministratore, chi ha il ruolo «Responsabile degli accessi» e l'auditor la vedono.

## Buono a sapersi

- **Il rischio accettato non lo decide chi lo chiede.** Per accettare un rischio residuo si chiede l'accettazione e decide un'altra persona nella scheda **Approvazioni**.
- **Regia non invia le notifiche alle autorità.** Prepara bozze con i campi compilati e quelli da verificare. Riferimenti e modelli vanno confrontati con il testo vigente.
- **La compliance officer non vede le campagne di revisione degli accessi**: le gestisce chi ha il ruolo **Responsabile degli accessi** o l'amministratore; l'auditor le legge.
- **Senza classificazione non ci sono scadenze.** Finché l'incidente è «Rilevato» nessuna notifica obbligatoria è aperta.
- **Chi segnala un rischio** non ha bisogno del ruolo di risk manager: la segnalazione va al gruppo Risk management, che la prende in carico.
- **Le valutazioni si possono cambiare.** Dopo nuovi fatti puoi tornare in **Valuta e tratta** e correggere probabilità, impatto e piano.
- **L'amministratore dell'organizzazione può fare tutto**, con motivazione registrata nell'audit.
- **Continuità operativa.** Le funzioni critiche hanno la loro analisi d'impatto (BIA) con RTO e RPO, collegata a incidenti e rischi: è descritta nella guida dedicata.

## Per approfondire

- [Registro delle informazioni e notifiche degli incidenti](../registro-notifiche.md): entità, bozze e notifiche volontarie.
- [Revisione degli accessi](../revisione-accessi.md): campagne su Regia e sulle applicazioni.
- [Continuità operativa](../continuita.md): BIA, RTO, RPO e piani.
- [Rischi, conformità e crisi (sviluppo)](../sviluppo/grc.md): API e dettagli tecnici.

## Capitolo successivo

[Capitolo 9: Architettura](09-architettura.md)

# Rischi, incidenti e conformità

*Capitolo 8 · Video 2:44 · per chi gestisce incidenti, rischi e conformità*

[![Guarda il video: Rischi, incidenti e conformità (2:44)](video/08-risks-compliance.it.jpg)](video/08-risks-compliance.it.mp4)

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
- Per la revisione degli accessi serve una campagna già chiusa: chi la gestisce la crea in **Configurazione → Accesso e sicurezza → Revisione degli accessi**.
- Il regime **DORA** si accende in **Rischi e incidenti → Configurazione**. Nell'organizzazione di esempio è attivo, ed è quello che vedi nel video. Se lo schema di un regime non è attivo, la classificazione non crea le sue notifiche obbligatorie.

## Il caso

Dopo il rilascio dell'App mobile 3.2.0, per 40 minuti i clienti di Demo S.p.A. non hanno potuto inviare bonifici istantanei. L'incidente è stato rilevato due ore fa e riguarda 120.000 clienti (il 14%), con una stima di danno economico di 150.000 euro e un danno di reputazione. Sono impattati l'App mobile clienti e il Modulo pagamenti.

Per una banca soggetta a DORA un fermo così non è solo un problema tecnico. Le norme chiedono di classificare l'incidente, e se è grave di notificarlo all'autorità entro termini che partono dalla **rilevazione**. Dopo, c'è una domanda più scomoda: perché è successo? Tutti i bonifici passano da un solo fornitore di pagamenti. È un rischio, e va registrato, valutato, trattato e collegato a un controllo che dia prova di come lo si tiene sotto controllo.

## Che cosa si vede nel video, passo per passo

### L'incidente (Stefano, incident manager)

1. **Apre «Rischi e incidenti», scheda «Incidenti».** Vede l'incidente «Bonifici istantanei non disponibili per 40 minuti», stato **Rilevato**: nessuna classificazione e nessuna scadenza. *Perché:* finché non si classifica, nessuna notifica obbligatoria è aperta.
2. **Apre l'incidente.** Le **applicazioni impattate**, App mobile clienti e Modulo pagamenti, erano state collegate alla segnalazione. *Perché:* da lì Regia ricava chi è toccato e cosa dipende da cosa.
3. **Scheda «Dettagli», sezione «Impatto e criteri».** Durata del fermo (40 minuti), clienti coinvolti (120.000, il 14%), impatto economico (150.000 euro) e reputazione. *Perché:* sono i numeri che le norme usano per decidere se un incidente è grave.
4. **Preme «Classifica».** Regia applica i regimi attivi, qui DORA, e in **Classificazione normativa** mostra quali criteri sono soddisfatti. *Che cosa cambia:* l'incidente avanza di fase e Regia calcola che cosa notificare.
5. **Legge le «Notifiche normative».** Ogni notifica ha la sua scadenza. L'orologio parte dalla rilevazione, non dalla classificazione, e le notifiche successive aspettano la tappa precedente. *Perché:* chi classifica tardi non guadagna tempo.
6. **Scorre la pagina e legge che i regimi si accendono in configurazione.** DORA qui è attivo; NIS2 e le soglie sono questioni di configurazione (vedi sotto).
7. **Apre la vista di crisi** con **Apri la vista di crisi**. Orologio, impatto sulle applicazioni, decisioni e bozza della notifica stanno in una sola schermata, anche da telefono. Regia prepara la bozza ma non invia nulla: l'invio lo fa una persona.

### Il rischio (Federica, risk manager)

8. **Apre la scheda «Rischi» e preme «Nuovo rischio ICT».** Vede il nodo: un solo fornitore regge tutti i bonifici istantanei.
9. **Scrive «Rischio» e «Descrizione».** Titolo «Dipendenza da un solo fornitore per i bonifici istantanei», descrizione «Ogni bonifico istantaneo passa da un solo fornitore di pagamenti: se si ferma, i clienti non possono pagare». Sceglie **Probabilità inerente** 4 e **Impatto inerente** 4. *Perché:* l'inerente è il rischio prima di ogni controllo.
10. **Sceglie l'«Applicazione esposta» Modulo pagamenti e preme «Crea il rischio».** Così il rischio compare anche sulla scheda del modulo.
11. **Legge il registro.** Il rischio vale 16 su 25, sopra la **soglia d'attenzione**: serve una decisione.
12. **Apre il rischio, scheda «Dettagli», poi «Valuta e tratta».**
13. **Indica la probabilità residua 2 e l'impatto residuo 3, il «Trattamento» «mitigare», e scrive il «Piano di trattamento»** («Contrattualizzare un secondo fornitore di pagamenti e provare il failover»). Salva. *Perché:* il residuo è ciò che resta con i controlli attivi; il piano dice come ci si arriva (si può aggiungere una **Scadenza del trattamento**).
14. **Collega il controllo.** Nel campo «Applicazione, asset, fornitore o controllo da collegare» cerca GRC-6, la continuità delle funzioni critiche, e preme **Collega**. Il controllo compare sotto **Controlli di trattamento**. *Perché:* un trattamento senza un controllo che lo realizza resta una promessa.

### Il controllo e la prova (Laura, compliance officer; Franco, auditor)

15. **Laura apre «Conformità», scheda «Controlli».** Il controllo GRC-6 ora risponde a un rischio e a DORA.
16. **Apre il controllo.** Vede responsabile, frequenza di verifica ed evidenze valide che lo sostengono.
17. **Franco apre «Configurazione → Accesso e sicurezza → Revisione degli accessi».** Legge ogni campagna senza poter cambiare nulla.
18. **Apre la campagna «Revisione accessi Q4: squadra canali».** Ogni voce è stata confermata o revocata, e non resta nulla da decidere.
19. **Segue l'evidenza.** Alla chiusura l'esito è diventato un'evidenza di conformità: il suo codice, per esempio EVI-12, è un link. *Perché:* l'auditor può seguire ogni esito fino alla traccia che lo prova.

Il video chiude con una didascalia che dice che regimi, criteri e scadenze sono di questa organizzazione e si cambiano in Configurazione.

### Dopo il video: la vita dell'incidente

Dopo la classificazione l'incidente va avanti con i suoi passi: **Prendi in carico**, **Segna come risolto**, poi la revisione dopo l'evento (postmortem) e la chiusura. Nella scheda **Dettagli** trovi la cronologia, il postmortem e le azioni correttive. Un incidente aperto e fermo da quattro ore chiede un aggiornamento nella vista di crisi.

### Che cosa cambia dopo ogni passo

| Passo | Che cosa nasce o si aggiorna | Chi lo vede |
|---|---|---|
| Classifica | Classificazione normativa e notifiche con scadenza | Chi gestisce gli incidenti; il cruscotto dei rischi |
| Crea il rischio | Una riga nel registro, con punteggio 16 su 25 | Il risk manager; la scheda dell'applicazione esposta |
| Valuta e tratta | Punteggio residuo (2 per 3), trattamento e piano | Il titolare del rischio |
| Collega | Il controllo sotto **Controlli di trattamento** | Il compliance officer, che lo vede nel controllo |
| Chiusura della campagna | Un'evidenza di conformità (per esempio EVI-12) | L'auditor, nel controllo che la riceve |

## Chi decide che cosa

- **Stefano** decide la classificazione e le notifiche da preparare.
- **Federica** decide come trattare il rischio e propone l'accettazione di ciò che resta. Chi chiede l'accettazione non la decide: decide un'altra persona nella scheda **Approvazioni**.
- **Laura** decide quali controlli sostengono le norme e quali evidenze mancano.
- **Franco** non decide: legge, e può seguire ogni esito fino alla sua evidenza.
- Il **titolare del rischio** è una persona precisa, che risponde della scadenza.

### Prova una soglia prima di cambiarla

In **Rischi e incidenti → Configurazione → Matrice**, chi può modificare la matrice sceglie **Modifica** e prova una soglia di attenzione. L’anteprima considera i rischi aperti visibili e usa il valore residuo quando esiste, altrimenti quello inerente. Nel video Federica esce senza salvare.

Se un rischio cambia fascia, apri la scheda e controlla chi decide il trattamento. Conserva separatamente la decisione, l’eventuale scadenza dell’eccezione e la prova che il controllo è stato eseguito. Per esempio, la revisione degli accessi dimostra chi ha verificato i permessi. Per vedere chi può firmare in caso di assenza consulta [Chi approva](11-administration.md).

![Anteprima della soglia sui rischi aperti](img/08-risks-compliance.it.jpg)

## Si può configurare

L'incidente, il rischio e la revisione mostrati sono **quelli dell'esempio**. In Regia regimi, criteri, scadenze, matrici, soglie e ruoli sono dati dell'organizzazione e si cambiano senza intervento dei tecnici. Per ogni voce trovi dove e chi può farlo (serve il permesso «Gestire rischi e fornitori ICT»; gli schemi anche a chi gestisce gli incidenti).

### Rischi e incidenti → Configurazione

- **A quali norme è soggetta l'organizzazione.** La casella **DORA** accende le etichette DORA sulle funzioni critiche, lo schema DORA di classificazione e i campi della notifica (LEI, tipo di entità). Se la spegni lo schema si disattiva; le notifiche già create non cambiano.
- **Gli schemi di classificazione** (quelli forniti, DORA e NIS2, che le organizzazioni adattano). Ognuno si attiva o disattiva e ha: **riferimento** (la citazione, mai il testo della norma), **criteri** (condizioni sui fatti dell'incidente: clienti coinvolti, durata del fermo, perdita di dati, impatto economico, funzione critica…), **regola dell'esito** (per esempio «grave» o «significativo») e **tappe di notifica**.
- **Le scadenze.** Ogni tappa ha un termine in ore o giorni da **rilevazione**, **classificazione** o da un'altra tappa. L'**Anteprima su un incidente** mostra l'esito di uno schema prima di salvarlo.
- **Le matrici del rischio.** Per ogni matrice (la predefinita è 5 per 5) si scelgono numero e nomi dei livelli di **Probabilità** e **Impatto**, le **fasce** del punteggio (contigue da 1 al massimo, con nome e tono) e la **soglia di attenzione**. Si può creare una matrice nuova, per esempio per i fornitori.
- **Preavvisi e registro delle informazioni.** Giorni di preavviso per contratti e per revisioni e trattamenti, ore di preavviso per le notifiche, colonne e ordine dell'esportazione del registro.
- **Accettazione del rischio residuo.** Politica a regole: sopra una soglia di punteggio residuo decidono certi ruoli (titolare del rischio, comitato rischi) in uno o più passi. Chi chiede non decide.
- **Esporta e importa** l'intera configurazione in JSON, per portarla da un ambiente all'altro.

### Altrove

- **I processi.** Rischio e incidente hanno un processo come ogni elemento: fasi, passaggi e regole si cambiano in **Processi** ([Automazioni](../automations.md)). Le regole possono reagire a eventi come l'accettazione di un rischio o l'avanzare di un incidente.
- **Conformità → Cataloghi, Applicabilità, Mappatura.** I cataloghi delle norme sono dell'organizzazione: si importano (anche in formato OSCAL o CSV), si modificano e si pubblicano. L'**Applicabilità** dice a quali applicazioni e perimetri si applica ogni requisito. La **Mappatura** lega i requisiti ai controlli.
- **I controlli.** Responsabile, frequenza di verifica (da cui dipende la validità delle evidenze) ed efficacia sono del controllo. Per l'efficacia, una **regola** dice quando proporre «efficace» o «a rischio»: la proposta del sistema la conferma una persona.
- **La revisione degli accessi.** Ogni campagna sceglie che cosa rivedere (ruoli alle persone, appartenenze ai gruppi, ruoli ai gruppi, esterni, o gli accessi alle applicazioni), **scadenza**, **frequenza del promemoria** (ogni 7 giorni se non cambi), **revisore predefinito**, un revisore per gruppo e che cosa succede alle voci non decise alla chiusura: si mantengono o si revocano. Non c'è una ripetizione automatica: la cadenza (per esempio ogni trimestre) è quella con cui l'organizzazione lancia le campagne. Chi le gestisce ha il ruolo **Responsabile degli accessi**, che si può dare in **Organizzazione → Chi può fare che cosa → Ruoli**.
- **Chi cambia queste regole.** Le modifiche alla matrice dei rischi, all'applicabilità e a chi accetta i rischi possono richiedere l'approvazione di un'altra persona ([Quattro occhi](../four-eyes.md)). Si torna a una versione precedente come in [Tornare a una versione precedente](../restore-version.md).

Non si configurano: le norme stesse (i testi vanno confrontati con quelli vigenti) e il fatto che Regia non invii mai le notifiche alle autorità.

## Consultare le evidenze

Apri **Rischi e conformità**, seleziona **Conformità** e poi **Evidenze**. Filtra per stato e apri il codice dell’evidenza per vedere i controlli collegati. Se il collegamento ricevuto mostra un avviso di accesso riservato, chiedi all’amministratore dell’organizzazione di verificare il permesso di lettura di Conformità (`grc.read`). Il permesso permette anche di consultare i cataloghi e i controlli. La convalida richiede autorizzazioni distinte.

## Se qualcosa non torna

- **Non compaiono notifiche dopo «Classifica».** Probabilmente nessuno schema è attivo, oppure i criteri non sono soddisfatti: leggi la **Classificazione normativa**, che dice quali criteri sono verdi.
- **Un'applicazione impattata manca.** Collegala dall'incidente con «Applicazione, asset o rischio da collegare».
- **Il rischio non compare nel registro.** Il filtro di fase mostra di solito solo i rischi aperti: cambialo se cerchi un rischio chiuso o accettato.
- **Non trovi il controllo da collegare.** Scrivi il codice (per esempio GRC-6) nella ricerca del campo. Se non esiste, il Compliance officer lo crea con **Nuovo controllo**.
- **Non puoi cambiare la configurazione.** Serve il permesso «Gestire rischi e fornitori ICT»: senza, la pagina la mostra in sola lettura.
- **La notifica ha campi «da verificare» o «mancanti».** Sono dedotti da Regia o non ricavabili dai dati: completali prima di inviare.
- **Il rischio non supera la soglia.** La soglia d'attenzione è della matrice usata: si legge e si cambia in **Configurazione**.
- **La campagna non si vede.** Solo l'amministratore, chi ha il ruolo «Responsabile degli accessi» e l'auditor la vedono.

- **BIA non valutabile.** Se il riepilogo di Continuità mostra un trattino per le analisi di impatto sul business (BIA) mancanti, collega prima le funzioni critiche alle [capability](09-architecture.md). Poi torna nel riepilogo e verifica il conteggio.

## Buono a sapersi

- **Regia non invia le notifiche alle autorità.** Prepara bozze con i campi compilati e quelli da verificare. Riferimenti e modelli vanno confrontati con il testo vigente.
- **La compliance officer non vede le campagne di revisione degli accessi**: le gestisce chi ha il ruolo **Responsabile degli accessi** o l'amministratore; l'auditor le legge.
- **Chi segnala un rischio** non ha bisogno del ruolo di risk manager: la segnalazione va al gruppo Risk management, che la prende in carico.
- **Il rischio accettato non lo decide chi lo chiede.** Per accettare un rischio residuo si chiede l'accettazione e decide un'altra persona.
- **Senza classificazione non ci sono scadenze.** Finché l'incidente è «Rilevato» nessuna notifica obbligatoria è aperta.
- **Scollegare un controllo** si fa dal rischio con **Scollega**.
- **Le valutazioni si possono cambiare.** Dopo nuovi fatti puoi tornare in **Valuta e tratta** e correggere probabilità, impatto e piano.
- **L'amministratore dell'organizzazione può fare tutto**, con motivazione registrata nell'audit.
- **Continuità operativa.** Le funzioni critiche hanno la loro analisi d'impatto (BIA) con RTO e RPO, collegata a incidenti e rischi: è descritta nella guida dedicata.

## Per approfondire

- [Registro delle informazioni e notifiche degli incidenti](../notification-log.md): entità, bozze e notifiche volontarie.
- [Revisione degli accessi](../access-review.md): campagne su Regia e sulle applicazioni.
- [Continuità operativa](../continuity.md): BIA, RTO, RPO e piani.
- [Rischi, conformità e crisi (sviluppo)](../development/grc.md): API e dettagli tecnici.
- [Approvazioni](../approvals.md) e [Quattro occhi](../four-eyes.md): chi decide e chi approva le modifiche.

## Capitolo successivo

[Capitolo 9: Architettura](09-architecture.md)

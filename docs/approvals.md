# Approvazioni

Molte cose in Regia passano da un'approvazione prima di andare avanti: una richiesta che entra in pianificazione, un budget, un trasferimento tra stanziamenti, un documento controllato, l'accettazione di un rischio, una deroga a un requisito, un'eccezione su una vulnerabilità, una deroga al gate di rilascio, il cancello di fase di un progetto. Chi deve decidere lo trova nelle sue **Approvazioni**; chi ha chiesto vede a che punto è nel percorso dell'elemento.

## Chi approva

Ogni iter di approvazione dice **chi deve approvare, in che ordine e oltre quali soglie**. Lo trovi nella pagina dell'area a cui appartiene, sempre con la stessa vista «Chi approva»:

| Cosa | Dove |
|---|---|
| Fasi di un processo (per esempio l'approvazione delle richieste) | **Processi** → apri il processo → scheda **Chi approva**. Dall'editor, il passaggio che chiede un'approvazione ha il link «Apri «Chi approva»». |
| Fasi protette di progetto | **Configurazione → Progetto → Chi approva** per le regole. Nel **Piano** del progetto trovi le firme della singola fase. |
| Budget e trasferimenti | **Finanza** → **Struttura** → «Chi approva» |
| Documenti controllati | Impostazioni di uno spazio documentale → «Chi approva» (vale per tutti gli spazi) |
| Accettazione dei rischi | **Rischi** → **Configurazione** |
| Deroghe ai requisiti | **Configurazione** → **Requisiti** → **Deroghe** |
| Eccezioni sulle vulnerabilità | **Configurazione** → **Vulnerabilità** |
| Deroghe ai gate di rilascio | **Configurazione** → **Gate di rilascio** |

### Come si legge

- **Lo gestisce**: chi può modificarlo. Per il budget chi gestisce la finanza, per i rischi il risk manager, per le vulnerabilità e i gate chi cura l'architettura, per i processi chi amministra i processi; i documenti controllati solo chi amministra l'organizzazione, che può sempre tutto. Gli altri vedono le stesse regole in **sola lettura**.
- **La tabella delle soglie**: ogni riga è una soglia, per esempio «Fino a 50.000 €», «Fino a 250.000 €», «Oltre 250.000 €». Vale **la prima riga che corrisponde**: per una richiesta da 100.000 € vale «Fino a 250.000 €». Per rischi, deroghe e vulnerabilità la soglia è il livello di rischio o la gravità, non l'importo. Dove non servono soglie c'è una sola riga, «Sempre».
- **Chi approva, in ordine** mostra i passi successivi. Per esempio, lo sponsor decide prima della PMO. Dentro un passo controlla la modalità. Con **Ne basta uno** il primo avente diritto può decidere. Quando occorrono tutte le firme, una sola approvazione lascia il passo in attesa delle altre.
- **Solo se…**: una regola può avere anche una **condizione** sui dati dell'elemento, scritta con le stesse frasi delle regole dei processi: «Dimensione è grande», «Metodologia non è correttivo», più condizioni insieme. Serve per esempio al cancello di fase di un progetto: «se la dimensione è grande approva anche la Design Authority», mentre un progetto piccolo chiede solo lo sponsor. La condizione si **combina** con le soglie (tutte devono essere vere). Dove non ci sono soglie (come nel cancello di fase) le regole con condizione stanno prima e l'ultima vale per tutto il resto: «In tutti gli altri casi».
- Verifica se il destinatario è una persona, un gruppo, un incarico sull’elemento o un organo di governo. Per gli organi contano anche le regole di voto e il quorum.
- **L'importo di una richiesta** è il budget approvato, anni promessi compresi; finché non ce n'è uno vale la stima massima. Così una richiesta stimata 140.000 € a cui ne sono stati dati 60.000 segue la regola dei 60.000.
- Per il budget e i trasferimenti una riga può dire «Nessuna approvazione»: sotto quella soglia non serve nessuno.
- Per il cancello di fase di un progetto una riga può dire «Nessuna firma: si apre da solo»: il cancello si apre quando i documenti richiesti fino a quella fase sono approvati. Si sceglie in modifica, regola per regola, con **Che cosa apre il cancello**; una regola lasciata vuota per sbaglio non si pubblica.
- Per i processi, sotto la tabella c'è cosa succede dopo la decisione: «Se approvata passa in «Pianificazione»», «Se respinta passa in «Respinta»», «Se rinviata passa in «Prioritizzazione»».

### Modificare

1. Premi **Modifica**. Si aprono i menu.
2. Cambia chi approva in ogni passo, **Aggiungi chi approva dopo** per un passo in più, **Aggiungi chi approva insieme** per un approvatore in parallelo, **Togli** per toglierlo.
3. **Aggiungi una condizione alla regola** apre il costruttore di condizioni sotto la riga; **Aggiungi una regola per un caso particolare** (dove non ci sono soglie) mette una regola con condizione prima dell'ultima, con gli stessi passi da cambiare. **Togli la condizione** la elimina. **Aggiungi una soglia** inserisce una riga prima di «Oltre», con gli stessi passi dell'ultima: cambi l'importo e chi approva. **Togli** accanto alla soglia la elimina.
4. Sotto compare **Cosa cambia se pubblichi**: le differenze scritte in frasi. Se ci sono approvazioni già aperte, lo dice: **restano con le regole di prima**, le nuove regole valgono per quelle che si aprono da quando pubblichi.
5. **Pubblica** rende effettive le modifiche; **Scarta le modifiche** torna alle regole in vigore.

Regia ti ferma se qualcosa non torna: un passo senza nessuno, una soglia che non scatterebbe mai perché quelle prima coprono già i suoi valori (le soglie vanno in ordine crescente), l'ultima soglia che non copre «tutto il resto», un ruolo o un organo che non esiste più, una persona non più attiva, una fase che non c'è nel processo.

Per le regole con condizione Regia controlla che la condizione sia scritta bene, che l'ultima regola valga per tutto il resto (senza condizione) e che nessuna regola senza condizione venga prima di una con condizione, perché quella dopo non scatterebbe mai. Una regola con condizione non conta come copertura delle soglie: serve comunque una regola finale per tutto il resto. Le condizioni si scrivono dove la politica vale per un tipo di elemento solo (per esempio il cancello di fase dei progetti, che guarda i dati del progetto).

Se qualcun altro ha pubblicato mentre lavoravi, Regia non sovrascrive: ricarica la pagina e rifai la modifica.

### Le versioni

Ogni pubblicazione crea una versione nuova. **Versioni precedenti** mostra chi ha scritto ogni versione, quando, e chi l'ha sostituita. Ogni modifica finisce anche nel registro di audit, con le regole di prima e di dopo.

### Opzioni avanzate

Per chi deve incollare molte regole, **Opzioni avanzate** (chiuso) mostra i passi come testo: passi separati da «→», approvatori dello stesso passo da «+», «organo:<tipo>» per un organo e «membro:<id>» per una persona.

### Condizione libera anche per budget e trasferimenti

Le politiche di budget e di trasferimento non riguardano un solo tipo di elemento, quindi non hanno «i dati di un tipo». Abbiamo scelto la strada più semplice: la condizione libera usa i **dati comuni** ai tipi coinvolti (richiesta e progetto), proposti dal costruttore con l'anteprima di quante richieste e progetti la soddisfano; il server rifiuta un dato che non esiste in tutti, con un messaggio che lo dice. «Importo» e «driver» non sono comuni, perché esistono solo sulla richiesta.

## Budget e richiesta: una catena sola, nessuno saltato in silenzio

Con l'impostazione **Insieme** (nelle regole del budget), chi ha approvato il budget non deve approvare di nuovo la richiesta dello stesso elemento. Regia però confronta gli approvatori: salta **solo i passi di chi ha già approvato il budget** (stesso ruolo, stesso organo di governo o stessa persona), e li segna «Approvata insieme al budget…». Gli altri passi restano da decidere e la richiesta li aspetta.

Un esempio: il budget da 10.000 € lo approva lo sponsor; la richiesta chiede sponsor e comitato investimenti. Quando la richiesta entra in approvazione lo sponsor è coperto, ma il comitato deve ancora decidere. Nella cronologia dell'elemento e nel registro compare «l'approvazione del budget ha coperto Sponsor; la richiesta aspetta ancora Comitato investimenti». Se invece la richiesta chiedeva solo lo sponsor, si chiude da sola come prima. Vale nei due versi: anche se la richiesta era già in attesa quando il budget viene approvato.

## Una campagna approvata tutta insieme

Quando una [campagna di demand](demand-campaign.md#una-sola-approvazione-per-tutte) si approva con una firma sola, la decisione vale per ogni richiesta dentro: il budget, per l'importo deciso, e la fase scelta nascono già approvati, con la nota «Deciso con la campagna «…»». Qui gli approvatori non si confrontano: chi ha deciso per tutte ha deciso al posto loro.

## Continuità delle firme di progetto

Apri **Piano** nel [progetto](guide/04-projects.md) e consulta il dettaglio delle firme. Controlla la fase, i documenti richiesti e i nominativi disponibili. Con una sola persona disponibile il lavoro può fermarsi alla prima assenza.

- Per copertura stabile assegna un gruppo con almeno due persone abilitate e scegli **Ne basta uno**. Entrambe possono intervenire subito.
- Per un’assenza con date precise usa la sostituzione descritta sotto.
- Per separare consegna e verifica configura un secondo passo con **Ne basta uno** e **Verifica indipendente**. Controlla che il gruppo abbia verificatori estranei alla realizzazione. Regia considera anche incarichi, assegnazioni e ore registrate sul lavoro collegato alla fase. Ricontrolla alla firma, anche per chi agisce in delega.

Prima di pubblicare controlla le [regole dell’organizzazione](who-does-what.md) e gli eventuali problemi di copertura. Gli iter già aperti conservano la versione iniziale. L’[amministratore](admin-ex-officio.md) mantiene la facoltà di intervenire d’ufficio con motivazione. Per i criteri dettagliati vedi il [motore delle firme](development/who-approves.md).

## Sostituti

Se vai in ferie o sei via per qualche giorno, puoi scegliere chi decide al posto tuo. Apri il **Profilo** e cerca la sezione **Quando sei assente**. Scegli la persona, il primo e l'ultimo giorno dell'assenza e cosa passa al sostituto: **Solo approvazioni** vuol dire i passi che aspettano te, cioè richieste, budget e timesheet. Puoi aggiungere una nota, per esempio «ferie».

Nei giorni scelti le tue approvazioni arrivano anche al sostituto. Le trova nella sua casella con la scritta **come sostituto di** e il tuo nome. Tu puoi sempre decidere lo stesso. Il sostituto riceve un avviso quando lo nomini e quando revochi la nomina. Nel registro delle attività resta scritto chi ha deciso e per conto di chi.

Ci sono alcune regole:
- non puoi avere due sostituti negli stessi giorni;
- non puoi scegliere una persona che in quei giorni è assente anche lei con un sostituto;
- due persone non possono sostituirsi a vicenda nello stesso periodo;
- il periodo dura al massimo un anno.

Puoi revocare una sostituzione in qualsiasi momento: se è in corso finisce subito, se deve ancora iniziare si cancella. Chi amministra l'organizzazione può fare le stesse cose per un collega, dalla sua scheda in **Configurazione → Persone**.

## Chi apre una richiesta non la approva

Chi apre una richiesta non può esserne lo sponsor, né approvarla o approvarne il budget, anche quando la manda in approvazione un collega. Se nel portale lo sponsor è il responsabile del reparto e la richiesta l'ha aperta proprio lui, Regia propone il responsabile del reparto sopra; se non c'è, lo sponsor lo indica il demand manager.

Dove chi chiede e chi decide sono la stessa persona, l'amministratore lo permette in **Configurazione → Persone → Ruoli**, con **Chi apre una richiesta può esserne lo sponsor e approvarne il budget**. Se nell'organizzazione c'è una sola persona non serve. In ogni caso l'amministratore può indicare sé stesso come sponsor delle richieste che apre e decidere d'ufficio, con un motivo che resta nella storia.

## Riassegnare un passo fermo

A volte un'approvazione si blocca: lo sponsor ha lasciato l'azienda, l'organo non si riunisce, nessuno risponde. Chi amministra quell'iter può affidare il passo a un'altra persona. Servono gli stessi permessi di «Chi approva»: per le fasi dei processi l'amministrazione dei processi, per budget e trasferimenti la finanza, per i rischi la gestione dei rischi. L'amministratore dell'organizzazione può sempre.

1. Apri la richiesta, scheda **Approvazioni**: sotto ogni passo ancora in attesa trovi **Riassegna…**.
2. Scegli la persona e scrivi perché: la motivazione è obbligatoria.

Il passo esce da «Da fare» di chi lo aveva ed entra in quello della persona scelta. Se tocca a lei adesso, riceve subito un avviso; se il passo viene dopo, l'avviso arriva quando sarà il suo turno. Sotto il passo resta la riga «Riassegnato da … a … il …» con chi l'ha fatto e il motivo; lo registrano anche la storia della richiesta e il registro delle attività.

Le decisioni già prese e gli altri passi non cambiano. Non si può affidare il passo a un utente del solo portale, né, quando vale la separazione dei compiti, a chi ha chiesto l'approvazione.

## Ratifica in seduta di una decisione presa fuori seduta

Un organo può decidere anche fuori dalle sedute: la presidente approva una richiesta urgente da «Da fare», senza aspettare la riunione. Se l'organo vuole che queste decisioni passino comunque dal verbale, nella pagina dell'organo si accende **Ratifica in seduta delle decisioni prese fuori seduta**.

- **Che cosa torna in seduta.** Solo le decisioni prese da quando l'impostazione è accesa. Spegnerla e riaccenderla non riporta indietro quelle di prima.
- **Dove si vedono.** Nella pagina dell'organo, nell'elenco «Da ratificare»: per ogni elemento il numero della deroga o della richiesta, chi ha deciso, quando e con quale commento.
- **Ratificata o non ratificata.** In seduta si registra l'esito. La decisione presa fuori seduta **non si annulla** in nessuno dei due casi: la richiesta resta com'è. Se non è ratificata, l'elemento riporta il fatto `ratification_denied`, che si può usare in «Chi approva» e nelle condizioni (per esempio per far rivalutare la deroga a un altro organo).
- **Che cosa lascia.** Un'attività sull'elemento, un avviso a chi aveva chiesto e una riga nel registro delle attività.
- **Ripetere non fa danni.** Registrare due volte lo stesso esito non cambia nulla.

L'ordine del giorno della seduta si arricchisce da solo con le decisioni da ratificare quando la funzione delle sedute è attiva sull'istanza.

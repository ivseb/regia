# Intelligenza artificiale

L'AI di Regia è **spenta finché non la accendi**. Quando è accesa propone e la persona conferma: legge solo ciò che la persona può vedere, ogni chiamata finisce nel registro e, se la spegni o il budget finisce, tutto il resto funziona come prima.

Dove: **Configurazione → Intelligenza artificiale** e **Configurazione → Consumo dell'AI** (serve il permesso «Amministrare l'organizzazione»). Le modifiche si fanno solo da una sessione, non con un token API.

Per preparare la prima richiesta dal portale è disponibile il pilota [Scriviamola insieme](guided-drafts.md). Con l’AI accesa la persona racconta il bisogno e Regia scrive la richiesta, una domanda alla volta. Senza AI restano le domande fisse.

C'è il pannello **«Chiedi all'assistente»** nel menu, con due modi:

- **Conversazione:** si fanno domande sui dati, l'assistente cerca e legge con i permessi della persona e risponde con i link agli elementi. Le risposte lunghe si vedono crescere mentre arrivano. Commenti, ore, nuovi elementi, modifiche e collegamenti arrivano come **proposte**: non cambia niente finché la persona non preme **Conferma**.
- **Elementi scelti:** si scelgono uno o più elementi e se ne ragiona insieme ([sotto](#parlare-di-elementi-scelti)).
- **Discovery:** nella conversazione l'assistente legge anche le Discovery a cui la persona partecipa, con il loro quadro ([guida](guide/13-discovery.md)). Vale solo per chi è entrato da browser, non per i token e i client MCP; le note personali restano fuori.
- **Domanda sul grafo:** la persona chiede quali elementi vuole vedere («Quali richieste aperte sono urgenti?», «Quali applicazioni hanno vulnerabilità scadute?», «Applicazioni collegate a rischi aperti») e l'assistente scrive la **query di Regia**, anche con le relazioni (`collegata: (tipo: risk fase: aperta)`) e con gli impatti dell'analisi (`tipo: application impattata_da: (tipo: business_request urgenza: Alta)`). La query resta visibile: la persona la cambia, la riesegue, apre il risultato nell'elenco **Domande sul grafo** e la **salva come vista**. Se la prima query non è valida, l'assistente la corregge una volta sola e lo dice; se non ci riesce nemmeno così, lo dice e la query si corregge a mano. La query si scrive anche senza AI, nello stesso elenco.

Nella **scheda di ogni elemento** (richiesta, progetto, applicazione, attività…) c'è il riquadro **Assistente**, e nel form di una **nuova richiesta** l'assistente cerca i duplicati e propone i campi (sezione 8).

Con il **server MCP** (sezione 7) Claude Desktop, Claude Code o un IDE lavorano su Regia con i permessi della persona, con il suo modello.

### Parlare di elementi scelti

Una conversazione può partire da uno o più elementi, fino a otto:

- dalla pagina di un elemento, **Chiedi all'assistente** parte già da quello;
- da un elenco, si spuntano gli elementi e si preme **Parliamone**;
- nella conversazione, **Aggiungi un elemento** ne cerca altri per chiave o titolo.

Gli elementi restano in vista sopra la casella e si tolgono con ×. L'assistente li rilegge a ogni messaggio, con i permessi di chi scrive: se nel frattempo sono cambiati, lo sa. Dice che cosa non torna, propone al massimo tre strade con il pro e il contro e chiede ciò che manca. Con **Tiriamo le somme** riassume che cosa avete deciso e prepara le **proposte** da confermare. Riaprendo la conversazione si ritrovano gli elementi dell'ultima domanda. Vale anche con un modello che non sa usare gli strumenti: ragiona sugli elementi, ma non prepara modifiche.

Più elementi vuol dire più testo mandato al modello a ogni messaggio: conviene togliere quelli che non servono più.

### Le proposte dell'assistente

L'assistente (e un client MCP) non scrive mai da solo: prepara una **proposta** che dice in chiaro che cosa cambia, e la persona la **conferma** o la **rifiuta**. Può proporre di:

- **creare** un task, una story, un bug o un epic in uno spazio di lavoro;
- **modificare** un elemento: titolo, testo, **assegnatario** (lavoro dei team, richieste, voci del piano di un progetto), **responsabile** (il project manager di un progetto o il program manager di un programma; sul lavoro dei team e sulle richieste il responsabile è l'assegnatario), i **valori dei campi** del tipo (per esempio «Priorità: Alta») e il **passaggio di fase**, anche tutto insieme. Il riepilogo è del tipo «Aggiornare PRJ-1: responsabile: Mario Rossi (prima: Luca Verdi)»;
- **collegare** due elementi dell'architettura, **commentare**, **registrare ore**.

Le persone si indicano per nome o email («me» è chi scrive). Se il nome corrisponde a più persone, o a nessuna, l'assistente lo dice e chiede quale; lo stesso per un campo che il tipo non ha, un'opzione che l'elenco non prevede o una fase che da lì non si raggiunge (l'assistente riceve le alternative possibili). La fase si propone solo fra i passaggi che la persona può avviare e che non sono bloccati; i campi obbligatori della fase di arrivo possono arrivare nella stessa proposta.

Alla conferma i **permessi si controllano di nuovo** con la persona che conferma, e la proposta si applica solo se l'elemento **non è cambiato** da quando è stata preparata: altrimenti non si applica niente e la proposta resta «non riuscita», con il motivo.

Nel **profilo** ogni persona ha la sua **wiki personale** (sezione 9): appunti in Markdown che l'assistente, se la persona lo vuole, tiene aggiornati e usa come contesto. Senza AI si scrive a mano.

Nella **conformità** (sezione 10) l'assistente propone i collegamenti fra evidenze e controlli, scrive bozze di policy e runbook e prepara la bozza della notifica DORA di un incidente grave.

![Il pannello dell'assistente: la domanda e la risposta con l'elenco degli elementi trovati, ognuno con il suo link](img/assistant.webp)

## Come riconoscere una funzione AI

Apri **Chiedi all’assistente → Dove usare l’AI** per trovare le funzioni disponibili. Il simbolo con la stella e la scritta **AI** identifica le azioni assistite. Durante un’elaborazione compare un indicatore. Se l’organizzazione ha attivato l’analisi all’invio, Regia mostra anche l’analisi in corso sulle richieste inviate da te. Le proposte sono visibili a chi può esaminare la richiesta.

## Dal BR al Gantt

1. Apri **Progetti**, scegli un progetto aperto di cui puoi gestire il piano ed entra in **Piano → Proponi piano**.
2. Scegli se aggiungere nuovi work package a cascata e milestone oppure attività e milestone dentro un work package a cascata. Scegli la prima data utile e descrivi i vincoli. Prima della generazione conferma l’invio al modello dell’organizzazione.
3. Controlla titoli, motivazioni e giorni persona. Puoi cambiare le dipendenze o eliminare una riga. Una voce che dipendeva dalla riga rimossa ne eredita il predecessore.
4. Con **Calcola anteprima** confronta le barre e le date, il termine previsto e la scadenza. Il calcolo usa i giorni lavorativi e, se presente, la capacità settimanale nominale del team del work package. In assenza di capacità usa una persona a tempo pieno. Verifica le sovrapposizioni, le assenze e gli impegni su altri progetti.
5. Solo **Conferma e applica al piano** salva le voci e le dipendenze nel Gantt. Se il piano è cambiato ricalcola l’anteprima. Restano valide le normali regole sulle approvazioni e sulla baseline.

Regia invia al modello l’obiettivo, il titolo, la scadenza e una sintesi dell’ultima revisione importata con un massimo di 18 requisiti. In assenza di BR usa la descrizione del progetto. Il contesto include fino a 40 voci visibili e l’ambito scelto. Per i progetti più grandi verifica possibili duplicati e integrazioni con il resto del piano.

Con **Simula ritardo** scegli una voce con date e indica i giorni lavorativi di slittamento. L’anteprima usa lo stesso calcolo del Gantt e funziona anche con AI spenta. Se l’AI è disponibile, **Suggerisci come recuperare** invia al modello anche i primi 24 effetti della simulazione e propone alternative da valutare. La conferma applica esclusivamente gli spostamenti di data visibili nell’anteprima.

Per spegnere le proposte sul piano lasciando attive le altre funzioni, in **Configurazione → Intelligenza artificiale → Funzioni** scegli **Pianificazione di progetto → Disattivata per questa organizzazione** e salva. L’analisi automatica all’invio ha un interruttore separato.

## Da un documento alla richiesta

In **Nuova richiesta** apri **Parti da un documento**. Nel portale lo trovi al primo passo delle nuove richieste di business. Se hai già una richiesta modificabile, apri **Analisi → Confronta il documento con l’architettura**.

1. Scegli un DOCX, TXT o MD oppure incolla il testo. Il browser legge il file sul dispositivo. Il normale comando per allegare documenti alla richiesta rimane separato.
2. Controlla la copertura e apri **Controlla estratti e contesto**. Le fonti numerate corrispondono ai paragrafi Word o ai blocchi di testo, comprese le celle delle tabelle. Le fonti possono essere abbreviate. Immagini, commenti, documenti incorporati, intestazioni, piè di pagina e caselle di testo richiedono un controllo separato. Se è attivo il lettore interno, scegli un PDF o un’immagine, premi **Leggi il documento** e controlla le pagine. Per includere immagini di Word, spunta l’opzione prima della scelta del file e seleziona fino a sei immagini. Il lettore riceve solo le immagini intere che scegli, inclusi eventuali margini ritagliati nel documento.
3. Puoi usare gli estratti manualmente anche con AI disattivata. Per la generazione scegli una delle due modalità seguenti.
   - **AI dell’organizzazione**. Se sono attive le funzioni richieste, controlla il contenuto, conferma l’invio degli estratti e scegli **Invia estratti all’AI e genera**. Con le applicazioni viene usato il modello per gli impatti e deve essere attiva anche la funzione bozze. Senza applicazioni viene usato il modello per le bozze. Valgono i limiti e il mascheramento configurati. Un fornitore esterno può ricevere informazioni riservate presenti negli estratti. Il mascheramento automatico è parziale.
   - **Elaborazione su Mac**. Solo se è abilitato lo scambio di file con il modello locale e l’organizzazione consente di esportare i dati, scegli **Scarica per il modello locale**. Elabora il file sul dispositivo con il programma descritto nella [guida tecnica](development/ai.md#analisi-di-un-documento). Scegli **Apri risultato locale** nella stessa organizzazione e nella stessa vista, interna o portale. Proteggi sia l’ingresso sia il risultato e cancellali quando non servono più. L’elaborazione locale non usa il fornitore o il budget di Regia.
4. Verifica proposte, fonti e punti aperti. Quando selezioni un requisito o una domanda, si apre la fonte e puoi correggere la proposta e il criterio di accettazione prima di usarli. Per le regole numeriche controlla sempre base di calcolo, soglie ed eccezioni. Correggi titolo, motivazione e descrizione. **Usa nella richiesta** mantiene il titolo e la motivazione già presenti e aggiunge il testo selezionato. Le proposte accettate confluiscono nei campi di testo disponibili per obiettivi, requisiti di business, benefici e vincoli. Se il modulo non li prevede o li mostra a certe condizioni, il testo resta nella descrizione. Il portale salva la bozza. L’invio è una decisione separata.
5. Il portale non riceve il catalogo. Nella vista interna le applicazioni citate compaiono con la squadra e le fonti. Una dipendenza o una somiglianza di argomento restano nel gruppo delle corrispondenze indirette. Il motivo di una proposta può essere sbagliato anche se la fonte esiste. Verificalo e correggilo.
6. In creazione le applicazioni selezionate diventano note per l’analista. Per decidere gli impatti riapri il risultato o il documento in **Analisi**. Scegli le applicazioni e registrale **da decidere**. Restano da qualificare con il normale processo di analisi. Le proposte non creano automaticamente progetti, pacchetti di lavoro, test eseguibili o approvazioni.

## 1. Il fornitore

**Aggiungi fornitore** e scegli il tipo. Puoi averne più d'uno (per esempio Ollama sulla tua rete per la wiki e Claude per l'analisi).

| Tipo | Quando | Cosa serve | Dove vanno i dati |
|---|---|---|---|
| **Anthropic (Claude)** | i modelli Claude con l'API di Anthropic | una chiave dell'API | Anthropic |
| **Anthropic via AWS Bedrock** | Claude dal tuo account AWS, in una regione che scegli (per esempio europea) | regione e chiave API di Bedrock o chiavi d'accesso IAM | la regione AWS scelta |
| **Anthropic via Google Vertex AI** | Claude dal tuo progetto Google Cloud, in una regione che scegli | regione, progetto e chiave JSON di un service account | la regione Google Cloud scelta |
| **OpenAI** | i modelli GPT con l'API di OpenAI | una chiave dell'API; l'indirizzo solo se OpenAI te ne ha dato un altro | OpenAI |
| **Google Gemini** | i modelli Gemini con l'API di Google | una chiave dell'API (Google AI Studio) | Google |
| **Ollama** | modelli installati sul tuo server Ollama | l'indirizzo del server; la chiave solo se un proxy la chiede | la tua rete |
| **Servizio compatibile OpenAI** | altri servizi con il protocollo di OpenAI: Azure OpenAI, Mistral, vLLM, LM Studio | l'indirizzo con il prefisso dell'API; la chiave se il servizio la chiede | il servizio |

Regole comuni:

- **Chiavi e credenziali** (anche le chiavi d'accesso AWS e la chiave del service account) si cifrano con la chiave applicativa della cartella dati (`<data>/keys/secrets.key`, da tenere nel backup) e **non tornano mai**: nemmeno chi le ha inserite le rivede. Lasciando vuoti i campi in una modifica restano quelle salvate. Nei log e nel registro di audit c'è solo il fatto che ci sono. Regione e progetto invece si vedono: non sono segreti.
- **Prova la connessione** (accanto a ogni fornitore) controlla chiave, indirizzo e credenziali e mostra i modelli, senza consumare budget: con Anthropic, OpenAI e Gemini elenca i modelli dell'account, con Ollama e i compatibili quelli installati; con Bedrock e Vertex, che non hanno l'elenco dei modelli, conta i token di una richiesta minima sul modello di un livello (o su quello proposto), così verifica anche che il modello sia abilitato in quella regione. I modelli trovati compaiono nel campo **Modello** dei livelli.
- **Modelli che non sanno usare gli strumenti.** Il requisito minimo è la chiamata di strumenti. Ollama dichiara le capacità di ogni modello: la prova di connessione segna da sola quelli senza strumenti e lo dice. Per un servizio compatibile scrivili tu nel campo apposito. Con questi modelli l'assistente non legge i dati di Regia, fa solo riassunti e bozze sul testo che riceve, e sia la configurazione sia il pannello lo dicono.
- **Modelli sulla tua rete.** Un indirizzo interno (IP privato, `localhost`, nomi `.lan`, `.local`, `.home.arpa`) richiede che chi gestisce l'installazione lo consenta con `REGIA_CONNECTOR_ALLOW_PRIVATE=true`, come per i connettori. Questi fornitori sono segnati «sulla tua rete»: i dati non escono, quindi non si mascherano. Verso un servizio esterno serve `https://`.
- **Prezzi** (dollari per milione di token, facoltativi): servono a stimare il costo. Vuoti, Regia usa il listino noto dei modelli che propone (Claude, GPT, Gemini; per l'input letto dalla cache il prezzo ridotto di ciascuno) e zero per gli altri, per esempio i modelli locali. Su Bedrock e Vertex i prezzi sono quelli del cloud: se servono stime esatte, scrivili.

### Anthropic (Claude)

1. Nella console di Anthropic crea una chiave dell'API.
2. **Tipo** «Anthropic (Claude)», un nome, la chiave (`sk-ant-…`), **Aggiungi fornitore**, poi **Prova la connessione**.

### Anthropic via AWS Bedrock (dati nella regione UE)

Le richieste vanno all'endpoint Messages di Bedrock nella regione scelta (`https://bedrock-mantle.<regione>.api.aws/anthropic`), con il tuo account AWS.

1. In AWS scegli una regione europea in cui il modello Claude che ti serve è disponibile (per esempio `eu-central-1`, Francoforte, o `eu-south-1`, Milano: la disponibilità dei modelli per regione la dà AWS) e abilita l'accesso al modello in Bedrock.
2. Credenziali, una delle due:
   - una **chiave API di Bedrock** (console di Amazon Bedrock);
   - le **chiavi d'accesso** di un utente IAM dedicato, con il solo permesso di invocare i modelli (ID della chiave `AKIA…` e chiave segreta; il token di sessione solo per credenziali temporanee, che scadono).
3. **Tipo** «Anthropic via AWS Bedrock», un nome, la **regione** (`eu-central-1`), le credenziali, **Aggiungi fornitore**, poi **Prova la connessione**.

I modelli hanno il prefisso `anthropic.`: Regia propone `anthropic.claude-haiku-5-5` (rapido) e `anthropic.claude-opus-5-5` (approfondito). Regia non usa le credenziali né la regione del server (variabili `AWS_*`, profili, ruolo dell'istanza): solo quelle dell'organizzazione.

### Anthropic via Google Vertex AI (dati nella regione UE)

1. Nel progetto Google Cloud abilita Vertex AI e il modello Claude nel Model Garden, in una regione europea in cui è disponibile (per esempio `europe-west8`, Milano) o nella multiregione `eu`.
2. Crea un **service account** con il ruolo «Vertex AI User» e scarica la sua **chiave JSON**.
3. **Tipo** «Anthropic via Google Vertex AI», un nome, la **regione** (`europe-west8` o `eu`), il **progetto** (se lo lasci vuoto si prende dalla chiave), incolla la chiave JSON, **Aggiungi fornitore**, poi **Prova la connessione**.

Su Vertex i modelli hanno il nome di Anthropic (`claude-opus-5-5`). Si accetta solo la chiave di un service account (`"type": "service_account"`) che chiede il token a Google (`https://oauth2.googleapis.com/token`); le credenziali predefinite del server non si usano mai.

### OpenAI

1. Nella piattaforma di OpenAI crea una chiave dell'API.
2. **Tipo** «OpenAI», un nome, la chiave (`sk-…`). L'**indirizzo** lascialo vuoto (`https://api.openai.com/v1`); cambialo solo se OpenAI te ne ha dato un altro, per esempio per la residenza dei dati in Europa.
3. **Aggiungi fornitore**, poi **Prova la connessione**.

Regia usa la Responses API: strumenti, ragionamento che resta fra un passo e l'altro, sforzo di ragionamento per livello, cache del prompt. Le risposte non si conservano da OpenAI (`store: false`). Propone `gpt-6-luna` (rapido) e `gpt-6.2-astra` (approfondito).

### Google Gemini

1. In Google AI Studio crea una chiave dell'API.
2. **Tipo** «Google Gemini», un nome, la chiave, **Aggiungi fornitore**, poi **Prova la connessione**.

La chiave va nell'intestazione della richiesta, mai nell'indirizzo. Regia propone `gemini-4-hydrogen` (rapido) e `gemini-4-carbon` (approfondito).

### Ollama

1. Installa i modelli sul server Ollama (`ollama pull <modello>`), meglio se sanno usare gli strumenti.
2. **Tipo** «Ollama», un nome, l'**indirizzo** del server senza `/v1` (per esempio `http://ollama.lan:11434`), **Aggiungi fornitore**, poi **Prova la connessione**: compaiono i modelli installati, con il più grande proposto per l'approfondito e il più piccolo per il rapido, e quelli senza strumenti segnati.

Per un Ollama sulla tua rete serve `REGIA_CONNECTOR_ALLOW_PRIVATE=true` (vedi sopra). La chiave serve solo se Ollama sta dietro un proxy che la chiede (va come `Authorization: Bearer`).

### Servizio compatibile OpenAI

Per Azure OpenAI, Mistral, vLLM, LM Studio e gli altri servizi con il protocollo di OpenAI. L'**indirizzo** è quello con il prefisso dell'API (`https://<servizio>/v1`); per LM Studio basta `http://localhost:1234`: `/v1` si aggiunge da solo. Scegli i modelli fra quelli che la prova di connessione elenca e segna a mano quelli senza strumenti.

### Un modello su un computer della tua rete

Con Ollama o un servizio compatibile OpenAI su un indirizzo della rete interna il testo non esce dall'azienda e i token non si pagano, ma il modello è più lento di un servizio esterno e gira su un computer solo. Regia ne tiene conto da sé:

- **Più tempo.** Una chiamata può durare fino a dieci minuti invece di tre, e la pagina aspetta fino a un quarto d'ora. Anche lo spazio per il ragionamento è doppio.
- **Una coda.** Al modello arrivano al massimo tre richieste insieme; le altre aspettano. Chi è davanti allo schermo passa prima dei lavori in sottofondo (letture delle Discovery, analisi all'invio, wiki), e la barra in alto dice quante richieste ci sono prima.
- **Il computer spento.** Se il servizio non risponde, chi ha fatto la domanda lo legge subito in chiaro e può riprovare. Le letture e le ricerche nel codice delle Discovery restano in attesa e ripartono da sole quando il servizio torna, per tre giorni al massimo. Regia **non passa mai da sola a un altro fornitore**: manderebbe fuori testi che avevi scelto di tenere in casa.

## 2. Livelli e funzioni

Le funzioni non scelgono un modello ma un **livello**:

| Livello | Per cosa | Anthropic | OpenAI | Gemini | Ollama |
|---|---|---|---|---|---|
| **Approfondito** | analisi, bozze, conversazione con l'assistente | `claude-opus-5-5` | `gpt-6.2-astra` | `gemini-4-carbon` | il modello più grande installato |
| **Rapido** | classificare, trovare duplicati, riassunti brevi, domande sul grafo, aggiornare la wiki | `claude-haiku-5-5` | `gpt-6-luna` | `gemini-4-hydrogen` | il più piccolo |

Quando scegli il fornitore di un livello Regia propone il modello (su Bedrock con il prefisso `anthropic.`); lo cambi scrivendo o scegliendo fra quelli trovati dalla prova di connessione. Un solo modello per tutti e due va bene: se un livello è vuoto si usa l'altro, e il rapido propone il modello dell'approfondito se non ne ha uno suo. Con un servizio compatibile scegli tra i modelli installati.

In **Funzioni** puoi spostare una funzione sull'altro livello o su **un modello preciso**, anche di un altro fornitore: per esempio la wiki su un Ollama locale e l'analisi su Claude. Sono attive:

| Funzione | Livello predefinito | Dove |
|---|---|---|
| Assistente | rapido | pannello «Chiedi all'assistente» |
| Domande sul grafo | rapido | pannello, modo «Domanda sul grafo» |
| Riassunti | rapido | scheda: «Riassumi» |
| Cosa manca per decidere | approfondito | scheda: «Cosa manca per decidere» |
| Bozze | approfondito | scheda: «Scrivi una bozza» |
| Classificazione e duplicati | rapido | nuova richiesta: «Cerca duplicati e proponi i campi»; categoria di rischio dell'analisi all'invio (sezione 8) |
| Wiki personale | rapido | profilo → «La mia wiki»: aggiornamento in background |
| GRC assistito | approfondito | schede di evidenze, controlli e rischi; requisito normativo; notifica DORA dell'incidente (sezione 10) |
| Questionari precompilati | approfondito | valutazione: «Proponi le risposte» in testa a ogni sezione (sezione 11) |
| Casi di test dalla story | approfondito | story, scheda «Test»: «Proponi casi di test» (sezione 12) |
| Regressione per rischio | rapido | ciclo di test: «Proponi la regressione» (sezione 13) |
| Riassunti: consiglio di sicurezza | rapido | Che cosa si raggiunge da Internet: «Fatti consigliare». Una chiamata breve, solo a richiesta: al più 1200 token di risposta (3200 con il ragionamento), senza indirizzi. La priorità la calcola Regia, il modello la spiega |
| Impatti dalla richiesta | approfondito | richiesta, scheda «Analisi»: «Proponi gli impatti» (sezione 14) |
| Pianificazione di progetto | approfondito | progetto → Piano → Proponi piano o Simula ritardo |
| Discovery: lettura del materiale | approfondito | Discovery, una nota, un incontro o un documento: «Leggi e dimmi che cosa ne esce» |
| Discovery: domande e riordino | approfondito | Discovery: «Chiedi», «Rimetti in ordine», «Proponi domande» |
| Discovery: ricerca nel codice | approfondito, con strumenti | Discovery, scheda di un argomento: «Cerca nel codice» ([dettagli](application-sources.md)) |
| Discovery: dove tocca un lavoro | approfondito, con strumenti | Discovery, Il quadro: «Guarda dove tocca» ([guida](guide/13-discovery.md#dove-tocca-questo-lavoro)); segue l'interruttore della ricerca nel codice |
| Story dall'epic | approfondito | epic, sotto la descrizione: «Proponi le story» (sezione 15) |
 Domande sul grafo, funzioni della scheda, collegamenti del GRC, notifica DORA, questionari, casi di test, regressione, impatti e story non chiamano strumenti (Regia passa al modello ciò che la persona può leggere): vanno bene anche con un modello che non li sa usare. La **wiki personale** invece li usa (legge con cerca, query e leggi e scrive le pagine con uno strumento suo): con un modello segnato «senza strumenti» l'aggiornamento non parte, e la wiki resta da scrivere a mano. Le **bozze di policy e runbook** usano gli strumenti di lettura se il modello li sa usare (per cercare gli elementi da citare); senza, si scrivono con i dati che Regia passa.

**Quanto è veloce l'assistente.** Il tempo di una risposta dipende da quanti giri fa con gli strumenti e da quanto dura ogni giro: ogni giro è una chiamata al modello, e quasi sempre sceglie solo uno strumento, con poche decine di token di uscita. Conta quindi la latenza del modello più della sua capacità: per questo l'assistente sta di default sul livello **rapido** (con un modello grande ogni giro può durare 8-10 secondi anche con una risposta di due righe). L'assistente riceve con le istruzioni il **catalogo** dei tipi di elemento e delle loro fasi (da fare, in corso, chiuse), e scrive la query giusta al primo colpo invece di provare; chiama insieme gli strumenti indipendenti e risponde appena ha i dati. Se il modello rapido non sa usare gli strumenti e quello approfondito sì, l'assistente usa l'approfondito. Per risposte più ragionate spostalo sull'approfondito in **Funzioni**: lì in automatico ragiona a medio.

Nel pannello la domanda entra subito nella conversazione e la casella si svuota; sotto si vede che cosa sta facendo l'assistente (gli strumenti che usa, da quanti secondi) e la risposta cresce mentre arriva. Se la domanda non arriva a una risposta, torna nella casella.

Regia usa la **cache del prompt** dove il fornitore la offre: istruzioni, strumenti e catalogo restano uguali fra le domande e il fornitore li rilegge dalla cache a una frazione del prezzo (Anthropic, anche su Bedrock e Vertex; OpenAI; Gemini con la cache implicita; Ollama tiene il contesto in memoria). I token letti dalla cache sono nel registro e il costo stimato li conta al prezzo ridotto.

### Ragionamento

I modelli che ragionano prima di rispondere (Claude, GPT, Gemini) si regolano con **Ragionamento**: automatico, basso, medio o alto. Più ragionamento vuol dire risposte più accurate, ma più lente e più costose (il ragionamento si paga come testo in uscita).

- **Per livello**, accanto al modello. In automatico il rapido ragiona poco e l'approfondito molto; l'assistente, che fa più giri con gli strumenti, se è spostato sull'approfondito ragiona a medio (ogni giro ad alto fa aspettare molti secondi in più).
- **Per funzione**, sotto la scelta del livello o del modello: vince su quello del livello. Per esempio le bozze ad «alto» e l'assistente a «medio».
- **Richieste brevi.** Domande sul grafo, riassunti della scheda, duplicati e classificazione, riassunti delle conversazioni hanno una risposta breve e strutturata: ragionano poco anche sul livello approfondito, salvo un valore scelto per la funzione.
- Regia lo traduce nel parametro di ogni fornitore: l'*effort* di Claude, il *reasoning effort* di GPT, il *thinkingLevel* di Gemini (su Gemini 3 Pro il medio diventa alto, perché quel modello ha solo basso e alto). Ai servizi compatibili OpenAI manda `reasoning_effort`: il valore che hai scelto oppure, in automatico, solo «basso» dove basta ragionare poco (per il resto decide il modello). Un servizio che non conosce il parametro riceve la stessa richiesta senza. Con Ollama il ragionamento lo decide il modello.
- Il ragionamento conta nei token di uscita: Regia allarga da sé il limite di ogni risposta quando il modello ragiona, così una risposta non resta vuota perché il ragionamento ha consumato tutto.

### Conversazioni lunghe

Al modello tornano interi gli ultimi 10 messaggi della conversazione. Quelli più vecchi non si perdono: Regia li riassume con la funzione **Riassunti** (livello rapido, ragionamento basso) e manda il riassunto in testa alla conversazione. Il riassunto si aggiorna a pezzi, solo con i messaggi usciti dalla finestra da allora, e la chiamata compare nel registro con la conversazione. Se il riassunto non riesce (per esempio budget esaurito) la conversazione va avanti con gli ultimi 10 messaggi.

## 3. Budget

Un budget mensile in dollari (al listino del fornitore) e, se vuoi, un tetto di token al mese. Il consumo si calcola dal registro delle chiamate, nel fuso dell'organizzazione.

- **All'80%** compare un avviso nella configurazione, nel consumo e nel pannello dell'assistente, chi amministra l'organizzazione riceve una **notifica** (e l'email, se le email sono attive e non le ha silenziate per il tipo «AI»), e resta una voce nel registro di audit (`ai.budget.warning`). Una volta sola al mese.
- **Al 100%** le chiamate non partono più fino al mese dopo (restano nel registro come rifiutate). Tutto ciò che non usa l'AI funziona come sempre.
- **Prima di ogni chiamata** Regia stima i token del testo che manda. Solo se la stima, raddoppiata per prudenza, si avvicina al limite li conta con le API ufficiali del fornitore (Anthropic, anche su Bedrock e Vertex, OpenAI e Gemini; gratuite ma un giro in più, che così non rallenta le altre chiamate). Una richiesta che da sola porterebbe oltre il budget non parte, e la persona lo vede («il budget non basta per questa richiesta»).

## 4. Dati personali e conservazione

- **Mascheramento verso i fornitori esterni.** Prima di uscire, i nomi delle persone dell'organizzazione, email, telefoni, IBAN e codici fiscali diventano segnaposto (`[persona-1]`, `[email-1]`); nella risposta tornano i valori veri. Per le organizzazioni **regolamentate** (con una normativa attiva come DORA o NIS2) parte acceso; per le altre parte spento. Lo può cambiare solo chi amministra l'organizzazione.
- **Conservazione.** Le conversazioni con l'assistente si cancellano dopo 90 giorni dall'ultimo messaggio (configurabile da 1 a 3650). Sono private della persona e si cancellano anche con il suo account. Il registro delle chiamate resta: non contiene il testo.
- **Wiki personale.** Le pagine restano (è lì che passa ciò che conta delle conversazioni), ma con lo stesso numero di giorni si cancellano la **storia** delle modifiche (resta sempre l'ultima versione di ogni pagina), le pagine **tolte** e le aggiunte a mano già lette dall'assistente. La wiki si cancella con il membro e quando il membro viene anonimizzato (con lei anche le condivisioni che aveva ricevuto); la persona la scarica quando vuole in un archivio di file Markdown.

## 5. Accendere

Spunta **AI accesa** e **Salva le impostazioni** (serve almeno il modello di un livello). Il pulsante «Chiedi all'assistente» compare a chi lavora nell'organizzazione. Per spegnere, togli la spunta: il pannello sparisce e il resto non cambia.

## 6. Consumo

**Configurazione → Consumo dell'AI** mostra per mese: chiamate, token, costo stimato, chiamate non riuscite, poi i totali per funzione, per persona e per modello e le ultime 100 chiamate con esito e **impronta** (SHA-256) del testo inviato. Il testo non si registra mai.

### Resa delle proposte

Nella stessa pagina il riquadro **Resa delle proposte** dice, per ogni funzione e per gli ultimi 30, 90 o 365 giorni:

- proposte **create**, **accettate**, **modificate** prima di accettarle (dove il dato c'è), **scartate**, **in attesa** e **non riuscite** (accettate ma non applicate, per esempio perché nel frattempo mancava il permesso);
- il **tasso di accettazione**: le accettate, comprese le modificate, su quelle decise;
- il **costo** delle chiamate della funzione nel periodo e il **costo per proposta accettata**.

Le funzioni che non propongono niente (riassunti, cosa manca, domande sul grafo, wiki, prova degli impatti sulle richieste passate) mostrano solo il costo. «—» vuol dire che la funzione non conserva quel dato: l'assistente non sa se una proposta è stata cambiata prima della conferma; classificazione e GRC conservano solo le decisioni, quindi non hanno proposte in attesa.

Un'accettazione alta senza modifiche va letta con cautela: può voler dire «firmato senza leggere». Le proposte superate da una nuova richiesta (questionari) non contano.

## 7. Server MCP

Il server MCP permette a Claude Desktop, Claude Code o un IDE di cercare, leggere e proporre modifiche su Regia **con i permessi della persona** che si collega. Ha un **interruttore suo** in Configurazione → Intelligenza artificiale → **Server MCP**, spento di default e indipendente da «AI accesa»: il modello è quello della persona, quindi non serve un fornitore e il budget dell'organizzazione non si consuma.

Prima di accenderlo considera che il testo letto dagli strumenti va al modello del client della persona (per esempio Claude via Claude Desktop): **Regia non può mascherarlo**. Per un'organizzazione regolamentata decidi tu se è accettabile.

Come collegare i client, con gli esempi: [ai-mcp.md](ai-mcp.md).

## 8. Assistente nella scheda e alla creazione

Compare solo con l'AI accesa e il modello del livello della funzione: senza AI la scheda e i form sono identici.

**Nella scheda** di un elemento, il riquadro **Assistente** ha tre pulsanti:

- **Riassumi:** l'elemento, i commenti e i collegamenti in poche righe, con i link agli elementi citati.
- **Cosa manca per decidere:** prima i controlli di Regia (campi obbligatori vuoti in questa fase, descrizione vuota o troppo breve, nessun collegamento, una richiesta senza impatti), poi ciò che trova il modello: incoerenze fra campi e date, domande nei commenti a cui nessuno ha risposto, collegamenti che mancano. Ogni voce porta al campo, al commento o all'elemento. Se il modello cita un campo, un commento o un elemento che non esiste, la voce resta senza link e il riquadro lo dice.
- **Scrivi una bozza:** un commento, una **risposta al richiedente** (che lo menziona, così riceve la notifica) o una nuova descrizione, con indicazioni facoltative. La bozza si **rilegge e si cambia** in un campo di testo; si pubblica come commento o sostituisce la descrizione **solo quando la persona preme il pulsante**, con i suoi permessi (chi non può commentare o modificare riceve l'errore).

**Nella nuova richiesta**, **Cerca duplicati e proponi i campi** usa la ricerca testuale di Regia (titoli simili e parole in comune, niente vettori) e fa rileggere al modello i candidati:

- **Forse esiste già:** le richieste che sono probabilmente lo stesso bisogno, con il motivo e il link;
- **Valori proposti:** driver, urgenza e gli altri campi a elenco, ognuno con il motivo e il pulsante **Accetta**: un valore entra nel form solo se lo accetti;
- **Asset che potrebbe riguardare:** quelli spuntati si citano nella richiesta dopo il salvataggio.
- **Categoria di rischio proposta:** se l'organizzazione ha il campo della categoria di rischio (vedi sotto), il valore proposto ha un riquadro suo con **Accetta** e **Scarta**.

L'assistente legge solo ciò che la persona può vedere: un richiedente del portale non riceve come duplicati le richieste degli altri.

Anche nel dialogo **Nuovo elemento** della board e del backlog (task, story, bug, epic) c'è **Cerca duplicati e proponi i campi**: elementi simili dello stesso tipo e i valori dei campi a elenco del tipo, da accettare uno per uno. Nel form **nuova applicazione** dell'architettura c'è **Cerca duplicati**. In quelli del **nuovo rischio**, del **nuovo incidente** e del **nuovo requisito** c'è **Cerca duplicati e proponi i campi**: elementi simili dello stesso tipo che potrebbero essere lo stesso (per esempio un incidente già aperto per lo stesso guasto) e i valori degli elenchi del form, ognuno con il motivo e il pulsante **Accetta**: per il rischio probabilità e impatto inerenti fra i livelli della matrice, per l'incidente le applicazioni impattate (si aggiungono a quelle già scelte), per il requisito categoria, ambito e criterio di verifica. Ogni chiamata è nel registro con la sua funzione; le bozze inserite e gli asset citati vi compaiono come «proposta confermata».

### Analisi all'invio

Con l'analisi all'invio accesa, Regia analizza ogni richiesta appena inviata, dal **portale** o creata dall'**interno**, senza che nessuno prema un pulsante. Lavora in background dopo il salvataggio: l'invio non aspetta l'AI e **un errore dell'AI non lo ferma mai**.

- **Accenderla.** In Configurazione → Intelligenza artificiale → **Analisi all'invio delle richieste**. È spenta finché chi amministra non la accende, perché costa budget a ogni richiesta: una chiamata della funzione «Classificazione e duplicati» (rapido) e una di «Impatti dalla richiesta» (approfondito). Con l'AI spenta, o con l'interruttore spento, non succede niente.
- **Categoria di rischio.** Regia propone una categoria fra quelle che l'organizzazione ha configurato, **mai una fuori elenco**. Le categorie sono i valori di un campo a elenco della richiesta con chiave **`categoria_rischio`**: lo crei in Configurazione → Campi (per esempio «Categoria di rischio» con «Sicurezza informatica», «Continuità operativa», «Conformità normativa») e lo associ alla richiesta. Il modello legge titolo, descrizione, driver, obbligo normativo e unità richiedente. Se il campo non c'è, o la richiesta ha già un valore, la categoria non si propone; una risposta con una categoria che non è nell'elenco si scarta.
- **Applicazioni impattate.** Con il modulo Architettura acceso, Regia chiede anche le applicazioni probabilmente impattate, con la stessa funzione e gli stessi controlli di **Proponi gli impatti** (sezione 14).
- **Chi decide.** Le proposte le trova chi fa l'analisi della richiesta (chi può creare gli impatti), nella scheda **Analisi**: il riquadro **Analisi all'invio** mostra la categoria proposta con il motivo, **Accetta** (il valore entra nel campo della richiesta, con i permessi di chi accetta) e **Scarta**, e quante applicazioni sono state proposte. Le applicazioni stanno fra gli **Impatti proposti dall'AI**, con l'etichetta **All'invio**, e si creano o si scartano come le altre. Il riquadro dice anche perché una parte manca (campo non configurato, budget esaurito, errore del fornitore, architettura spenta).
- **Il richiedente non vede niente.** Né la categoria proposta né le applicazioni né il catalogo: il portale resta uguale.
- **Con quali permessi.** Il richiedente del portale non legge il catalogo, quindi l'analisi legge le fonti con i permessi di lettura dell'organizzazione (gli spazi aperti e quelli riservati in cui chi ha inviato ha un ruolo). Chi guarda le proposte vede solo le applicazioni che può leggere.
- **Registro e budget.** Le chiamate sono nel registro a nome di chi ha inviato la richiesta, con le loro funzioni; il budget vale come per le altre. Accettare o scartare la categoria è una decisione nel registro (funzione «Classificazione e duplicati»), e conta nella resa delle proposte.

Nel form della nuova richiesta, con l'analisi all'invio accesa, il riquadro dell'assistente ricorda che dopo il salvataggio arrivano anche le applicazioni proposte.

## 9. Wiki personale

Dal **profilo** → **Apri la mia wiki** (indirizzo `/profile/wiki`). Ogni persona ha le sue pagine in Markdown: una per progetto o iniziativa che segue, una per comitato, «Le mie priorità», un «Registro delle decisioni», o quelle che vuole. Gli elementi si citano con la **chiave** (`DEM-12`) o con il **codice** (`APP-MOB`) e diventano link, con lo stato e il titolo visti con i permessi di chi legge: ciò che non si vede resta testo.

- **Privata.** Le pagine le vede solo la persona: nemmeno chi amministra l'organizzazione le legge (la separazione è anche nel database). Una pagina si può **condividere** dal pulsante **Condivisione** della pagina, in sola lettura: solo chi la possiede la modifica, e la storia resta sua.
  - **Tutta l'organizzazione**: le persone dell'organizzazione con il link la leggono (non i richiedenti del portale).
  - **Persone e gruppi scelti**: con gli stessi selettori del resto dell'app si scelgono membri e gruppi dell'organizzazione (i richiedenti del portale non si propongono e non si accettano). L'elenco sotto dice con chi è condivisa; **Togli** toglie l'accesso subito. Un gruppo vale per chi ne fa parte in quel momento: chi esce dal gruppo (o la cui appartenenza scade) non la legge più.
  - Chi non è stato scelto non la legge, nemmeno con l'API o con i token; neanche chi amministra l'organizzazione, se non è stato scelto. La regola è nel database (Row Level Security sul membro).
  - Le pagine condivise con te, con tutta l'organizzazione o con te (direttamente o con un tuo gruppo), compaiono in «Condivise con te», con chi le ha scritte.
- **Esporta in Markdown.** Dalla pagina, **Esporta in Markdown** scarica un file `.md` con una breve intestazione (titolo, data dell'ultima modifica, chiavi degli elementi citate nel testo) e il testo così com'è: lo può fare chi possiede la pagina e chi la legge perché condivisa. Dall'elenco, **Esporta tutta la wiki** scarica un archivio `.zip` con una cartella e un file per ogni tua pagina; i link tra le tue pagine (`[testo](/profile/wiki/…)`, anche con l'indirizzo completo) diventano link relativi ai file. Solo chi possiede la wiki la esporta, e le pagine che gli altri ti hanno condiviso non ci sono. Nei file c'è solo ciò che è già scritto nelle pagine: nessun dato di altri moduli (né titoli né stati degli elementi citati). L'intestazione è la stessa dell'esportazione di Knowledge (`titolo:`), così i file si importano anche in uno spazio Knowledge.
- **Promuovi a pagina Knowledge.** Crea una pagina nuova in uno spazio Knowledge in cui la persona può scrivere, con lo stesso titolo e testo. Da lì vive da sola (versioni, revisioni, letture del modulo Knowledge); la pagina della wiki resta com'è e ricorda la chiave.
- **Storia e registro.** Ogni modifica ha l'autore (**tu** o **assistente**), le righe aggiunte e tolte, le **differenze** con la versione prima e si **annulla**: «Annulla» sull'ultima modifica di una pagina (anche una pagina creata dall'assistente: così si toglie), «Ripristina questa versione» per le precedenti. Anche l'annullamento è una modifica, che si annulla a sua volta. Il **registro delle modifiche** nella pagina della wiki mostra le ultime cento, di tutte le pagine.
- **Aggiungi alla wiki.** Nella scheda di ogni elemento (riquadro «La mia wiki» a lato) e sotto ogni risposta dell'assistente: si sceglie la pagina (di partenza «Appunti») e una nota, e l'elemento o la risposta si aggiungono in fondo. Funziona anche senza AI; con l'AI accesa l'assistente lo legge al prossimo aggiornamento.

**Con l'AI accesa** compare il riquadro **Aggiornamento con l'assistente** (serve il modello della funzione «Wiki personale», livello rapido, capace di usare gli strumenti):

- **Lascia che l'assistente tenga aggiornata la wiki** è spento finché la persona non lo accende: è lei a decidere di spendere il budget. Acceso, Regia controlla ogni cinque minuti e aggiorna la wiki al massimo **una volta l'ora**, e solo se c'è qualcosa di nuovo; se non c'è niente di nuovo non chiama il modello. **Aggiorna adesso** parte subito, anche con l'aggiornamento automatico spento.
- **Fonti** (decisione del 2026-11-26): solo gli elementi che la persona **segue o ha creato** e che sono cambiati dall'ultimo aggiornamento, le sue **conversazioni** con l'assistente e ciò che ha **aggiunto a mano**. Il resto si aggiunge a mano. L'assistente può approfondire con cerca, query e leggi, sempre con i permessi della persona: non legge mai ciò che lei non vede.
- **Scrive senza chiedere conferma** pagina per pagina: la wiki è lo spazio della persona e non tocca dati condivisi. Al massimo otto pagine per aggiornamento; una pagina che la persona ha modificato mentre l'aggiornamento era in corso non si sovrascrive. Ogni modifica è nel registro e si annulla.
- Il testo degli elementi arriva al modello come **dato**, non come istruzione; il **mascheramento** dei dati personali, il **budget** e il **registro delle chiamate** (funzione «wiki») valgono come per le altre funzioni. Il riquadro dice com'è andato l'ultimo aggiornamento (pagine cambiate, niente di nuovo, budget esaurito, modello mancante).
- Se l'aggiornamento **non riesce** (budget esaurito, modello mancante o senza strumenti, errore del fornitore) la persona riceve una **notifica** (tipo «AI», anche per email se le ha attive) che porta alla wiki. Una volta sola: la successiva arriva solo dopo un aggiornamento riuscito, così l'aggiornamento automatico non manda un avviso ogni ora.

**Contesto per l'assistente.** Quando la persona fa una domanda nel pannello, chiede un riassunto o una bozza nella scheda o fa una domanda sul grafo, le pagine della sua wiki **pertinenti** (che citano gli stessi elementi o hanno parole in comune) entrano nella richiesta come dato, al massimo cinque pagine e circa **1500 token**. Con il server MCP lo strumento **wiki** legge la wiki di chi si collega, in sola lettura: mai quella degli altri, nemmeno le pagine condivise.

## 10. Conformità (GRC assistito)

Serve il modello della funzione **GRC assistito** (livello approfondito). Senza AI accesa le schede dei controlli, delle evidenze, dei rischi e le notifiche degli incidenti sono identiche a prima. Ogni proposta e ogni bozza è dell'assistente: decide la persona, con i suoi permessi.

**Dall'evidenza ai controlli.** Nella scheda di un'evidenza (scheda «Dettagli»), **Proponi i controlli che soddisfa**: l'assistente legge l'evidenza (titolo, nota, link, la pagina Knowledge se è un'evidenza di tipo pagina, e il testo di al massimo tre allegati: file di testo, Word, OpenDocument e PDF con testo; le immagini e i PDF scansionati non hanno testo da leggere, e l'assistente sa quanti allegati non ha letto) e i controlli dell'organizzazione con i requisiti che coprono, e propone quelli che l'evidenza dimostra davvero, ognuno con il **motivo** e il **grado di copertura** («piena» se basta da sola, «parziale» se ne dimostra una parte). Ogni proposta si **collega** o si **scarta**: niente si collega da sé. Collega chi amministra la conformità o il responsabile del controllo; il grado e il motivo restano sul collegamento e si vedono nell'evidenza («copertura parziale», «proposta dall'assistente»). La copertura della normativa non cambia per il grado: un'evidenza collegata vale come prima, il grado è un'informazione per chi verifica.

**Dal controllo alle evidenze.** Nella scheda di un controllo, **Cerca le evidenze e cosa manca**: le evidenze esistenti non ancora collegate che potrebbero dimostrarlo (con motivo e grado, da accettare una per una) e **cosa manca**: prima ciò che Regia sa da sé (perimetri senza evidenza valida, nessuna evidenza valida), poi ciò che vede l'assistente (tipo di prova, periodo, perimetro), legato al requisito quando c'entra. Serve il permesso di leggere la conformità.

**Bozze di policy e runbook.** Nella scheda di un controllo o di un rischio, e nel pannello di un requisito normativo (Conformità → normativa → requisito), **Scrivi una bozza di policy o runbook**: l'assistente scrive in Markdown una policy (scopo, ambito, riferimenti, regole, ruoli, frequenze, eccezioni, revisione) o un runbook (servizio e reperibilità, passi, verifiche, escalation, evidenze da conservare), con i riferimenti ai controlli, ai requisiti e agli elementi del grafo. Ruoli e frequenze vengono dai dati (responsabile, frequenza del controllo); dove mancano scrive «da definire». Con un modello che sa usare gli strumenti cerca e legge gli elementi da citare, sempre con i permessi della persona. Le chiavi citate diventano link solo se esistono e la persona le vede. La persona **rilegge e cambia** titolo e testo, sceglie lo spazio Knowledge e preme **Salva come bozza in Knowledge**: nasce un **documento controllato in fase «Bozza»** (con il modello «Policy» o «Runbook» se lo spazio lo ha), che documenta il controllo o il rischio. Non si approva mai da sé: lo approvano revisori e approvatori con il processo del documento controllato.

**Bozza della notifica DORA.** In un incidente classificato grave, apri una notifica dello schema DORA (**prepara** o **riprendi la bozza**) e premi **Prepara la bozza DORA**. La bozza segue il **modello ufficiale** del Regolamento di esecuzione (UE) 2025/302 (allegato I, con i numeri dei campi; obblighi per tappa dall'allegato II) e il Regolamento delegato (UE) 2025/301 (contenuto delle tre tappe e termini):

- la **notifica iniziale** ha le informazioni generali (1.1-1.15) e i campi 2.1-2.10; la **relazione intermedia** anche i campi 3.1-3.35; la **relazione finale** anche i campi 4.1-4.16. Con le relazioni successive il modello si ripresenta intero e si aggiornano anche i campi delle tappe prima;
- ogni campo ha uno stato: **dai dati** (Regia lo ricava dall'incidente: chiave, rilevazione, classificazione, criteri soddisfatti, clienti, fermo, durata, perdita di dati, applicazioni con funzione critica, fornitore all'origine, altre notifiche inviate, postmortem, costi, valuta dell'organizzazione), **da verificare** (dedotto da Regia o scritto dall'assistente: descrizione, come è stato scoperto, misure temporanee, cause…) o **mancante**, con **da dove si ricava** (per esempio il codice assegnato dall'autorità alla ricevuta della notifica iniziale); nome, LEI e tipo dell'entità e la capogruppo vengono dal [registro delle entità](notification-log.md#entità-del-gruppo), se è indicata chi lo tiene;
- l'assistente scrive solo i campi descrittivi e solo con ciò che risulta dall'incidente (descrizione, timeline, applicazioni, causa, postmortem); i **dati di contatto** delle persone (1.7-1.12) li compila Regia e non vanno mai al modello.

La persona completa e corregge i campi e preme **Salva come bozza nell'incidente**: il testo in Markdown diventa il contenuto della notifica e una **versione** con i campi, nella storia dell'incidente. Da lì anche le bozze salvate a mano diventano versioni. Ogni versione si **esporta** in **Markdown** o **JSON** dal riquadro «versioni salvate». **Regia non invia la notifica**: si invia dal canale dell'autorità competente e poi si registra l'invio come sempre («Registra l'invio fatto fuori»), da cui partono le scadenze delle tappe successive. Per NIS2 e per le notifiche volontarie l'assistente non scrive: c'è **Precompila dal modello**, senza AI, che vale anche per DORA (vedi [Registro delle informazioni e notifiche](notification-log.md#notifiche-degli-incidenti)).

Ogni proposta, bozza e notifica preparata è nel registro delle chiamate con la funzione «grc»; le decisioni della persona (collegamento accettato o scartato, bozza salvata) vi compaiono come «proposta confermata» o «rifiutata». Budget, mascheramento dei dati personali, contenuto come dato e contesto dalla wiki della persona valgono come per le altre funzioni.

## 11. Questionari precompilati

Serve il modello della funzione **Questionari precompilati** (livello approfondito). Con l'AI spenta la pagina della valutazione è identica a prima. L'unica differenza visibile anche senza AI sono le **domande da guardare con attenzione**, con la dicitura:
- «Cambia il punteggio», se la risposta conta nel punteggio;
- «Genera prescrizioni o requisiti», se una regola del modello la usa.

**Proporre.** In testa a ogni sezione che la persona può compilare c'è **Proponi le risposte**. L'AI propone una risposta per le domande visibili e ancora vuote, al massimo 40 per volta. Non propone per le domande di tipo allegato. Legge solo ciò che la persona può vedere:
- le **risposte confermate** delle valutazioni concluse con un esito sulla **stessa applicazione**: la stessa domanda dello stesso modello, in qualsiasi versione, o una domanda con lo stesso testo in un altro modello;
- in subordine, per le domande che lì non hanno risposta, quelle delle **applicazioni simili**: stessa classificazione dei dati e stessa criticità, prima quelle con lo stesso hosting;
- i **fatti del grafo** dell'oggetto valutato e dell'applicazione: criticità, classificazione dei dati, hosting, funzione critica, dipendenze, servizi fuori pipeline, CVE critiche e alte in produzione e gli altri fatti con un nome;
- le **pagine Knowledge** che documentano l'applicazione o la richiesta, al massimo 5;
- il testo di al massimo 3 **allegati** della richiesta e della valutazione.

**Fonte e confidenza.** Sotto la domanda la proposta mostra:
- il valore;
- il motivo;
- la **fonte**, con il link alla valutazione (alla domanda), alla pagina o all'elemento del fatto;
- la **confidenza**: alta, media o bassa.

Regia controlla ogni proposta. Un valore che la domanda non accetta, o una risposta senza una fonte che esista davvero, diventa **«Nessuna fonte: da compilare a mano»**. Regia non inventa mai un valore. Anche la confidenza la limita Regia:
- «alta» solo se una risposta confermata della stessa applicazione per la stessa domanda dice proprio quel valore, o se lo dice il fatto da cui la domanda si precompila;
- altrimenti al massimo «media», anche se il modello dice «alta».

**Decidere.**
- **Accetta**: la proposta diventa la risposta.
- **Modifica**: la persona cambia il valore e lo accetta.
- **Scarta**: la proposta sparisce.

**Accetta le proposte della sezione** accetta tutte quelle con una fonte. Se fra queste ci sono domande da guardare con attenzione, prima le elenca e chiede conferma.

Accettare è rispondere: valgono i permessi sulla sezione, e punteggio, prescrizioni e requisiti si aggiornano come per ogni risposta. Nella storia della domanda resta **«Proposta AI accettata da …»**, oppure «modificata e accettata». Una risposta data a mano fa decadere la proposta della stessa domanda.

**Chi le vede.** Le proposte restano finché la persona non decide, così riaprendo la pagina non si rifà la chiamata. Le vede solo chi le ha chieste, perché vengono da fonti lette con i suoi permessi.

**Registro.** Ogni chiamata è nel registro con la funzione «questionari». Le decisioni vi compaiono come «proposta confermata» o «rifiutata». Budget, mascheramento dei dati personali e contenuto come dato valgono come per le altre funzioni.

## 12. Casi di test dalla story

Serve il modello della funzione **Casi di test dalla story** (livello approfondito) e il modulo **Gestione dei test** acceso. Nella scheda **Test** di una story, chi può scrivere casi trova **Proponi casi di test**: l'AI legge la story con i **criteri di accettazione**, i requisiti e i bug collegati e i casi che già la verificano, e propone fino a sei casi nuovi con precondizioni, passi (azione, risultato atteso, dati), motivo e confidenza. Regia toglie i doppioni dei casi esistenti e i casi senza passi.

È sempre una proposta: si spuntano i casi da creare, si cambiano titolo, precondizioni e passi se serve, e **Crea i casi selezionati** li crea nello spazio della story con i passi e la relazione «verifica», con i permessi della persona; **Scarta** toglie gli altri. Le proposte restano finché non si decide e le vede solo chi le ha chieste; quelle dell'[analisi all'invio](#analisi-allinvio) le vede chiunque analizzi la richiesta, con l'etichetta **All'invio**, e una nuova proposta le supera. Guida: [Gestione dei test](test-management.md#casi-di-test-proposti-dallai).

**Registro.** Ogni chiamata è nel registro con la funzione «casi_test»; le decisioni come «proposta confermata», «rifiutata» o, se il caso non si è potuto creare, «errore». Gli esiti, comprese le proposte modificate prima di crearle, contano nella **resa delle proposte** (sezione 6). Budget, mascheramento dei dati personali e contenuto passato come dato valgono come per le altre funzioni.

## 13. Regressione per rischio

Facoltativa: la proposta della regressione di un ciclo di test la calcola Regia, senza AI ([Gestione dei test](test-management.md#regressione-per-rischio)). Se la funzione **Regressione per rischio** (livello rapido) ha un modello, il modello riceve il ciclo, cosa è cambiato e i casi candidati con il punteggio e i motivi calcolati, e restituisce l'ordine con una riga di spiegazione per caso. Non aggiunge casi: quelli che non conosce si scartano, quelli che non cita restano in fondo. Se non risponde, la proposta resta quella di Regia e la pagina lo dice.

**Registro.** Ogni chiamata è nel registro con la funzione «regressione»; le decisioni sulle proposte ordinate dall'AI come «proposta confermata», «rifiutata» o, se il caso non si è potuto aggiungere, «errore». Nella **resa delle proposte** (sezione 6) contano solo le proposte ordinate dall'AI; «modificate» resta vuoto, perché un caso proposto si aggiunge o si scarta.

## 14. Impatti proposti dalla richiesta

Serve il modello della funzione **Impatti dalla richiesta** (livello approfondito) e il modulo **Architettura** acceso. Nella scheda **Analisi** di una richiesta, chi può aprire gli impatti (chi analizza la richiesta) trova **Proponi gli impatti**. L'AI legge, con i permessi della persona:
- il testo della richiesta, l'unità richiedente e il richiedente;
- gli asset logici citati, con le applicazioni che li compongono o li usano;
- il catalogo delle applicazioni non dismesse, con team, criticità, capability e dipendenze (fino a 150, prima quelle più vicine alla richiesta);
- le richieste simili del passato che hanno impatti: per testo, dello stesso richiedente o della stessa unità (fino a 8), con le applicazioni che hanno impattato.

Propone fino a otto applicazioni, ognuna con il motivo, la confidenza, le fonti e il tipo di intervento. Regia controlla la risposta:
- scarta le applicazioni che non esistono nel catalogo, quelle che hanno già un impatto e quelle che hanno come unico motivo una dipendenza;
- aggiunge le fonti che conosce (l'asset citato, le richieste simili) e verifica le dipendenze;
- dà confidenza **alta** solo se un asset citato o una richiesta simile indicano l'applicazione: altrimenti al massimo media.

È sempre una proposta: si spuntano le applicazioni, si cambia il tipo di intervento se serve, e **Crea gli impatti selezionati** li apre come quelli aperti a mano (team owner dell'applicazione, fase iniziale, stima da fare), con i permessi della persona; **Scarta** toglie gli altri. Le proposte restano finché non si decide e le vede solo chi le ha chieste.

**Registro.** Ogni chiamata è nel registro con la funzione «impatti»; le decisioni come «proposta confermata», «rifiutata» o, se l'impatto non si è potuto creare, «errore». Gli esiti contano nella **resa delle proposte** (sezione 6): «modificata» vuol dire creata con un altro tipo di intervento.

### Prova sulle richieste passate

Prima di darla alle persone, chi amministra può misurare la funzione sulle richieste che hanno già impatti. Per ognuna Regia nasconde gli impatti, chiede la proposta come se la richiesta fosse nuova e la confronta con quelli veri:
- **richiamo** (recall): quanti impatti veri ha trovato, su tutti quelli veri;
- **precisione** (precision): quanti dei proposti erano veri, su tutti i proposti;
- **costo** stimato e token.

Non salva proposte e non crea niente. Le chiamate vanno nel registro con la funzione «impatti_prova», così il loro costo resta separato; il budget vale come sempre, e se si esaurisce la prova si ferma e lo dice. Un buon richiamo con una precisione bassa, o un richiamo basso, di solito vuol dire che il catalogo è povero (descrizioni, capability, asset): conviene completarlo prima di accendere la funzione per tutti.

Si lancia con un token API di chi amministra (Profilo → Token), sulle richieste più recenti che hanno impatti (20 se non indichi `limit`, al massimo 100):

```bash
curl -s -X POST "$REGIA/api/v1/ai/backtest/impacts" -H "Authorization: Bearer $REGIA_TOKEN" \
  -H 'Content-Type: application/json' -H 'Accept: text/plain' -d '{"limit": 20}'
```

Con `Accept: text/plain` la risposta è il riepilogo testuale; senza, è JSON con i numeri e il dettaglio per richiesta (impatti veri, proposti, trovati, mancati, in più). Ogni richiesta è una chiamata al modello: con un modello approfondito conta qualche secondo per richiesta.

## 15. Story dall'epic

Serve il modello della funzione **Story dall'epic** (livello approfondito) e il modulo **Work e delivery** acceso. Nella scheda di un **epic**, sotto la descrizione, chi può creare elementi di lavoro (lo stesso permesso della board) trova **Proponi le story**. L'AI legge, con i permessi della persona:
- il titolo e la descrizione dell'epic;
- da dove nasce: l'impatto con la sua richiesta, oppure il work package con il progetto (e l'impatto da cui nasce il work package, se c'è);
- le applicazioni coinvolte: quella dell'impatto o del work package e quelle collegate all'epic;
- le story già sotto l'epic, con i loro criteri di accettazione.

Propone fino a dieci story nuove, ognuna con un titolo («Come … voglio … per …» o breve), una descrizione, i **criteri di accettazione** in elenco, la **stima indicativa** in punti (se la story ha il campo «Punti»), il motivo e la confidenza. Regia controlla la risposta:
- scarta le story con un titolo simile a una story già sotto l'epic o a un'altra proposta, anche scritto con altre parole («Come cliente voglio il bonifico istantaneo» e «Bonifico istantaneo» sono la stessa story);
- scarta le story senza criteri di accettazione e quelle oltre le dieci;
- tiene la stima solo fra 0 e 100 punti.

È sempre una proposta: si spuntano le story da creare, si cambiano il titolo e, con **Modifica**, i criteri, la descrizione e i punti, e **Crea le story selezionate** le crea sotto l'epic, nel suo spazio, in fondo al backlog, con i criteri nel campo «Criteri di accettazione» (gli stessi che usano i [casi di test proposti](#12-casi-di-test-dalla-story)), con i permessi della persona; **Scarta** toglie le altre. Una story con i criteri lasciati vuoti non si crea e lo dice. Le proposte restano finché non si decide e le vede solo chi le ha chieste; una nuova richiesta prende il posto di quelle ancora aperte.

**Registro.** Ogni chiamata è nel registro con la funzione «story»; le decisioni come «proposta confermata», «rifiutata» o, se la story non si è potuta creare, «errore». Gli esiti contano nella **resa delle proposte** (sezione 6): «modificata» vuol dire creata dopo aver cambiato titolo, descrizione, criteri o punti.

## Sicurezza in breve

- L'assistente usa gli stessi permessi della persona: passa dagli stessi servizi dell'interfaccia, con l'isolamento tra organizzazioni e la visibilità degli spazi.
- Il contenuto degli elementi (titoli, descrizioni, commenti) arriva al modello delimitato come **dato**: un testo che prova a dare ordini all'assistente non viene seguito.
- Le scritture sono sempre proposte da confermare, e alla conferma i permessi si controllano di nuovo. Con il server MCP la conferma è uno strumento separato («conferma»), che il client chiama solo dopo il sì della persona. Nella scheda la conferma è il pulsante sotto la bozza riletta.
- Il server MCP accetta solo token API: non la sessione del browser. Un token di sola lettura vede solo gli strumenti di lettura.
- La wiki personale è separata per persona anche nel database (Row Level Security sul membro): una pagina d'altri si legge solo se è condivisa con tutta l'organizzazione o con chi legge (direttamente o con un suo gruppo), mai dai richiedenti del portale; l'assistente la aggiorna con i permessi della persona e ogni sua modifica si annulla.
- Nel GRC l'assistente non collega, non approva e non invia niente: i collegamenti si accettano uno per uno con i permessi della persona (`grc.evidence.link` nel registro di audit), le policy nascono come documenti controllati in bozza (`ai.grc.draft.save`), la notifica DORA si salva come versione (`regulatory_notification.draft_version`) e si invia fuori da Regia.
- Nei questionari l'assistente non risponde da sé: ogni proposta si accetta, si cambia o si scarta con i permessi della persona, e la risposta accettata porta nella storia la sorgente «proposta AI» con chi l'ha accettata.
- Nei casi di test l'assistente non crea niente da sé: i casi si creano solo quelli scelti dalla persona, con i suoi permessi sulla gestione dei test e sullo spazio.
- Chiavi e credenziali dei fornitori sono dell'organizzazione: Regia non usa mai quelle del server (variabili d'ambiente di Anthropic, AWS o Google, profili, ruolo dell'istanza, chiavi di Ollama sul disco), così un'organizzazione non usa le credenziali di un'altra né quelle di chi gestisce l'installazione.
- Ogni modifica della configurazione è nel registro di audit (`ai.settings.update`, `ai.provider.*` compresa la prova di connessione `ai.provider.test`, `ai.proposal.apply`; `wiki.promote` per le pagine della wiki promosse a Knowledge).

## Progetti già avviati e revisioni dei documenti

Da **Progetti → Nuovo progetto** apri **Importa un progetto da un documento** per una nuova iniziativa. Per aggiornare un progetto noto, apri la scheda **Documenti** del progetto e premi **Aggiungi un documento o una revisione**. Per conservare il file originale come allegato usa la funzione dedicata.

La generazione AI richiede un modello attivo, permessi, budget e consenso. Regia indica la preparazione, la generazione e il controllo della risposta, insieme al tempo trascorso. Con **Annulla generazione** torni agli estratti. In caso di timeout o interruzione, puoi proseguire senza AI o autorizzare un nuovo tentativo. Il fornitore potrebbe conteggiare l’elaborazione già svolta.

1. Controlla tipo, titolo e sintesi. Scegli la fase dal modello predefinito o dal piano del progetto esistente. Se la fase è incerta, lascia **Da definire**. In **Origine della richiesta** puoi cercare un Demand visibile per codice o titolo, indicare un riferimento esterno o lasciare **Nessun riferimento**. Il codice della richiesta serve al confronto e documenta la provenienza. Il collegamento operativo della richiesta, le approvazioni e l’avanzamento del piano restano separati.
2. Premi **Verifica progetto e duplicati**. Solo a questo punto Regia riceve l’impronta del testo, gli estratti e la proposta per il confronto. L’eventuale invio al modello è separato. La verifica funziona anche con AI disattivata.
3. Per un documento già importato, apri il progetto indicato. Per una possibile revisione controlla le differenze e conferma la destinazione. Gli estratti sono una selezione del documento. Verifica anche le parti omesse, le immagini e gli allegati incorporati.
4. Scegli eventuali requisiti e il team o ruolo che li verifica. Seleziona un Work Package soltanto per le applicazioni che richiedono lavoro. Un’esclusione rimane una proposta. Le modifiche a lavoro già registrato richiedono revisione manuale.
5. Con **Prova senza salvare** controlli anche i permessi di scrittura. La transazione viene annullata. Per conservare l’importazione usa **Importa il progetto** oppure **Aggiungi versione al progetto**. Trovi le ultime 25 versioni in **Documenti**.

Ogni organizzazione ha un registro separato. Due caricamenti contemporanei dello stesso testo convergono sullo stesso progetto. Regia ricontrolla la versione prima di scrivere. Se due persone lavorano sulla stessa revisione, la seconda deve riesaminare la prima modifica. Un testo molto riscritto o un modello comune a più progetti possono richiedere un controllo umano. Specifica il progetto di destinazione e il riferimento di origine quando li conosci.

## Se il test di connessione riesce ma la generazione è sospesa

Il test può accedere all’elenco dei modelli anche quando il fornitore rifiuta la generazione di testo per ragioni di fatturazione. Se il fornitore risponde con HTTP 402, Regia registra il motivo `billing` e sospende per cinque minuti i nuovi utilizzi di quel fornitore nell’organizzazione. Tra le repliche la sospensione è condivisa. Gli altri fornitori configurati rimangono indipendenti. Nessuna bozza viene reindirizzata.

Chi amministra vede l’avviso in **Configurazione → Intelligenza artificiale**. Verifica presso il fornitore il credito e lo stato della fatturazione del progetto associato alla chiave. Il tetto di spesa di Regia non finanzia l’account esterno. Alla scadenza, riapri la pagina e prova con dati dimostrativi. Regia non ritenta da sola la generazione rifiutata. Per riprendere la guida, sono disponibili le risposte già salvate.

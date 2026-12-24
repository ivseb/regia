# DevSecOps: i pannelli

Per iniziare da un solo gruppo consulta [Adozione progressiva delle vulnerabilità](cve-adoption.md).

Chi risponde della sicurezza e vuole prima il quadro e le decisioni parte da [Sicurezza in sintesi](security-posture.md).

## Le voci del menu

Ogni voce risponde a una domanda e vale per ogni ambiente, non solo per la produzione.

| Voce | A che cosa risponde |
|---|---|
| **Sicurezza in sintesi** | come siamo messi e che cosa aspetta una decisione |
| **Mappa** | che cosa abbiamo, da dove si raggiunge e che cosa è a rischio |
| **Applicazioni** | che cosa va corretto, in quale ordine ed entro quando |
| **Pipeline** | quali modifiche sono ferme e chi le deve sbloccare |
| **Azioni** | che cosa è stato chiesto, a che punto è e se è stato corretto |
| **Test di sicurezza** | quali prove sono state fatte e che cosa hanno trovato |
| **Dettagli tecnici** | le pagine per servizio, ambiente e singola vulnerabilità |

### Mappa

Ogni riquadro è un'applicazione e si legge da solo: nome, area e asset logico, che cosa aggiornare ed entro quando, come sta in ogni ambiente. In cima ci sono quelle aperte a Internet, poi quelle a cui si arriva passando da un'altra, quelle che chiedono un accesso, quelle interne. Quelle senza problemi gravi restano un numero che si apre.

- **Raggruppa per** area o asset logico: un'applicazione in due asset si vede in tutti e due.
- **Mostra** quanto è importante, invece di che cosa correggere.
- **Ambiente** guarda solo ciò che gira lì. «Non ancora pubblicate» sono le applicazioni che una pipeline costruisce ma che non girano da nessuna parte: vanno controllate e corrette prima di uscire.
- **Mai controllate** non vuol dire a posto: nessuna pipeline ha mai mandato niente.

### Applicazioni

Lo stesso insieme, in ordine di quando va fatto il lavoro: in ritardo, entro 7 giorni, entro un mese, più avanti. **Stessa correzione** mette insieme le applicazioni che si sistemano con lo stesso aggiornamento. La ricerca trova anche per libreria, asset o responsabile.

Contano i problemi critici e quelli usati in attacchi. Se in produzione un problema è già chiuso ma in collaudo no, l'applicazione resta nell'elenco e dice «Solo in collaudo», senza la scadenza che valeva per la produzione.

### Pipeline

Una riga per applicazione, anche quando ha tanti repository e tanti rami. Le righe sono divise per chi deve muoversi:

- **Ramo principale rotto**: da lì escono le versioni nuove, quindi si sistema per primo. La riga dice quale controllo non passa, da quanti giorni e dove guardarlo.
- **Basta guardarle**: i controlli sono passati e manca la revisione di una persona.
- **Da sistemare**: una pull request che non passa i controlli o è in conflitto. Tocca a chi l'ha scritta.
- **Nessuno deve muoversi** e **Non arriva niente** restano chiuse. La seconda elenca le applicazioni di cui nessuna pipeline ha mai mandato niente, e porta a collegarle.

Le barrette sono gli ultimi dieci controlli del ramo principale, dal più vecchio: alte e rosse quelle non passate. Un ramo di lavoro senza pull request non chiede niente a nessuno, anche se non passa: conta fra quelli **in corso**. **Fermi** sono i rami senza attività da più giorni di quelli scelti in **Configurazione → DevSecOps**.

Aprendo un'applicazione, **Rami e modifiche** ha la stessa divisione, con tutti i rami di tutte le sue parti.

### Azioni

Davanti a un problema grave, nella pagina dell'applicazione, **Che cosa puoi fare** dà tre risposte:

- **Chiedi di correggere**: chi risponde dell'applicazione riceve una richiesta sola, con tutte le correzioni e la data;
- **Accetta il rischio per un po'**: serve un motivo e una data, e decide chi è indicato dalla politica delle eccezioni;
- **Non ci riguarda**: la parte difettosa qui non si usa. Per i problemi più gravi può servire una seconda persona.

Il dialogo dice che cosa succede dopo. Poi tutto si ritrova in **DevSecOps → Azioni**, diviso per ciò che serve adesso: ciò che aspetta te, ciò che è in ritardo, ciò che è fatto ma non ancora controllato, ciò che va avanti e ciò che è finito negli ultimi 30 giorni. Ci sono anche i rischi da accettare, i «non ci riguarda» da confermare e le analisi fatte partire da un pulsante. La stessa riga si vede nella pagina dell'applicazione, sotto **Che cosa è stato chiesto**.

Una correzione passa da quattro momenti: mandata, presa in carico, fatta, controllata.

- **La chiude un controllo, non una persona.** Appena un'analisi o un rilascio mostrano che il problema non gira più in nessun ambiente, la richiesta si chiude e chi l'ha fatta riceve un avviso. Se il rischio viene accettato, o il problema non conta, si chiude dicendolo.
- **Se era data per fatta ma un controllo successivo trova ancora il problema**, torna a chi la deve correggere, con gli ambienti in cui l'ha trovato. Lo sanno tutti e due.
- **Se per sette giorni nessun controllo la conferma**, torna fra ciò che aspetta la sicurezza: forse la pipeline non manda più i dati.
- **Serve più tempo?** Chi risponde propone una data e dice perché. Finché la sicurezza non risponde vale quella di prima.
- Un sollecito si può mandare una volta al giorno, e aggiunge i problemi comparsi nel frattempo.

Le domande a parole (perché è uscita una versione, un chiarimento su un rischio) si chiudono quando chi le ha fatte legge la risposta.

### Servizi esterni

Ciò che usiamo e non è nostro. Vale una regola sola: **ciò che gira da noi, anche se l'ha fatto qualcun altro, sta fra le applicazioni; ciò che gira da altri sta qui.** La voce è in **Architettura**; se quel modulo è spento, è in **DevSecOps**. Gli stessi servizi si vedono nella pagina di ogni applicazione che li usa.

Un servizio si usa in uno di tre modi: ci lavorano le persone in abbonamento, lo chiamano le applicazioni, oppure il suo codice gira nelle nostre pagine. Nome e fornitore sono liberi: Regia non ha un elenco di fornitori.

L'elenco è diviso per che cosa serve adesso:

- **Da censire**: una pipeline ha trovato l'indirizzo e nessuno ha ancora detto che cos'è. Si descrive, si unisce a un servizio che c'è già, o si dice che è un indirizzo nostro e non viene più segnalato.
- **Da sistemare**: manca chi ne risponde, non si sa che dati vede o dove li tiene, vede dati di persone senza un accordo, li tiene fuori dall'Unione europea, l'accordo è scaduto o scade entro 60 giorni, nessuno risulta usarlo.
- **A posto**, **Non più in uso** e **Indirizzi nostri**.

Che cosa si può fare:

- **Aggiorna la scheda**: lo fa chi amministra Architettura o DevSecOps, chi risponde del servizio, la persona a cui è stato chiesto. Se nessuno ne risponde e lo usano solo le tue applicazioni, lo puoi descrivere tu.
- **Chiedi a qualcuno**: la persona riceve un avviso. Quando non manca più niente la richiesta si chiude da sola e chi l'ha fatta riceve un avviso.
- **Va bene così**: serve un motivo, che resta scritto. Vale per ciò che manca oggi: se domani manca altro, il servizio torna da sistemare.
- **Non si usa più**: se una pipeline lo trova ancora torna fra quelli da sistemare; se non lo trova più, la pagina dice da quale giorno.

Se il fornitore è nel [registro dei fornitori](security-posture.md), si collega: contratto e scadenza si leggono da lì e non si scrivono due volte. Un'applicazione riservata resta nascosta a chi non la può vedere: al suo posto c'è scritto «applicazioni riservate».

Le pipeline li mandano con `regia-ci external`: leggi [Servizi di altri](pipeline-integration.md#servizi-di-altri).

## Dettagli tecnici

Le pagine di dettaglio rispondono a sei domande, una per pagina. Vale per applicazioni molto diverse: un repository solo o tanti componenti, pipeline di qualunque sistema, installazioni GitOps, app negli store, software di terze parti.

| Pagina | A che cosa risponde |
|---|---|
| **Da decidere** | che cosa chiede una decisione a qualcuno, adesso |
| **Cruscotto** | come sta ciò che gira, in grafico, su tutte le applicazioni |
| **Sviluppo** | su quali rami si lavora, se la pipeline passa, se il ramo porta vulnerabilità nuove |
| **Rilasci e certificazioni** | che cosa esce insieme, che cosa manca, con quali prove |
| **Ambienti** | quale versione gira dove, e quante vulnerabilità gravi ha |
| **Vulnerabilità** | che cosa fare per chiuderle |

Il nome di un'applicazione, in ogni pagina, apre la sua scheda, dove c'è tutto:

- **Che cosa fare**: gli aggiornamenti da fare, quanti problemi gravi chiude ognuno e in quali ambienti, perché contano, e il pulsante per chiederli a chi ne risponde. **Tutte le correzioni** apre anche quelle meno gravi.
- **Che cosa gira adesso**: per ogni ambiente la versione, da quando, il change e chi ha approvato, le vulnerabilità di oggi e quelle del giorno del rilascio, quando è stata analizzata. Fuori dalla produzione dice che cosa cambierebbe: quante ne chiude e quante ne porta.
- **Rami**: per ogni ramo dove gira, anche in un ambiente temporaneo, le sue vulnerabilità, la pipeline e quanti commit non sono ancora usciti.
- **Le tappe dal ramo alla produzione**, con i nomi che usa la sua pipeline.
- **Versioni**: che cosa è stato pubblicato e dove gira.
- **L'applicazione**: importanza, dati che tiene, team, asset e dove gira. Vengono dal catalogo di Architettura, si leggono anche se quel modulo è spento e si cambiano dalla scheda del catalogo.

La pagina si aggiorna da sola ogni minuto. I numeri valgono per l'ultima analisi ricevuta, di cui si legge la data; oltre 8 giorni l'analisi è segnata come vecchia. Le CVE escono anche quando il codice non cambia: per vederle subito conviene che la pipeline analizzi ogni giorno le versioni installate.

## Come lo sa

- **La pipeline racconta, Regia ascolta.** Rami, pipeline, analisi, versioni e installazioni arrivano come eventi, da `regia-ci`, da una chiamata HTTP o dai connettori di GitHub, GitLab e Gitea. Gli eventi sono in [API DevSecOps](devsecops-api.md).
- **Nessun evento è obbligatorio.** Ognuno accende una parte e il resto funziona lo stesso. Ciò che non arriva si vede come «non arriva», mai come «a posto»: l'elenco per applicazione è in **Configurazione → DevSecOps → Collegamenti delle pipeline**.
- **I nomi restano i tuoi.** Rami, ambienti, fasi e versioni si vedono come li manda la pipeline.
- **Si seguono i rami, non le persone.** Regia non mostra chi ha scritto il codice. Dice solo se una pull request l'ha aperta un robot.

## Da decidere

Una riga per servizio e motivo: una vulnerabilità usata in attacchi nel mondo, una scadenza che il rilascio previsto non rispetta, una versione approvata e non installata, una correzione urgente mai tornata nel ramo principale, un segreto nel codice, una pipeline ferma, una proposta pronta da unire, un ambiente temporaneo dimenticato. Chi non chiede niente non compare.

Si raggruppa per urgenza, prodotto, responsabile o fornitore. **Solo i miei team** lascia le applicazioni dei tuoi team.

## Cruscotto

Parte dalla produzione. I filtri (asset, area, ambiente, origine, periodo) valgono per tutta la pagina e restano nell'indirizzo, quindi una vista si può mandare a qualcuno.

- **I numeri in cima**: vulnerabilità critiche e alte, servizi usciti con un controllo bloccante non passato, servizi fermi da tempo, installazioni da analizzare. Accanto c'è il confronto con una settimana fa. Un clic su un numero lascia nella tabella solo i servizi che lo fanno salire.
- **Andamento**: le critiche e le alte delle versioni che giravano ogni giorno, per 30 giorni, 3 mesi o un anno. Non contano quelle su cui qualcuno ha già deciso. Se prima si analizzavano meno installazioni, la pagina lo dice.
- **Dove sono**: area, asset o applicazione per riga e ambienti in colonna. Un clic su una casella filtra la pagina.
- **Servizio per servizio**: versione, change, vulnerabilità di oggi e del rilascio divise tra immagine e codice, andamento, controlli, data dell'analisi.
- **Che cosa è uscito**: le versioni installate nel periodo, raggruppate per change.

## Sviluppo

- **Una riga per ramo o pull request.** Per ognuno: l'esito della pipeline, con le fasi che si aprono, e quante vulnerabilità gravi porta o chiude rispetto alla destinazione.
- **Chi sta fermo esce dalla vista.** Un ramo unito o chiuso esce subito, uno fermo dopo 30 giorni. Restano sempre il ramo principale, i rami duraturi e quelli legati a un ambiente. I giorni si cambiano in **Configurazione → DevSecOps**.
- **Chi non ha lavoro in corso** sta dietro un pulsante in fondo.
- **Aggiornamenti e immagini**: le proposte di Renovate e Dependabot, e le immagini da ricostruire. Un'immagine compare solo se ricostruirla chiude delle vulnerabilità: l'età da sola non conta.

## Rilasci e certificazioni

I rilasci sono divisi per chi deve muoversi: installati solo in parte, da approvare, da installare, da preparare. Quelli usciti da poco stanno in fondo, chiusi. Ogni riga dice che cosa fare adesso, o quale regola del gate lo ferma. Aprendola si vedono i componenti, le prove e che cosa manca. La ricerca trova per nome, versione, change o componente.

Un rilascio raccoglie i componenti che escono con lo stesso change, anche uno solo. **Preparato**, **approvato** e **installato** sono tre momenti diversi. Per ogni componente si vedono la versione di partenza e quella di arrivo, le vulnerabilità gravi prima e dopo, e le prove: analisi, prove automatiche, qualità, revisione. Accanto c'è che cosa manca.

Il rilascio di un asset tiene insieme più applicazioni con un solo change: compare da quando lo pianifichi, con ciò che è pronto, ciò che è atteso dalla pipeline e ciò che resta fuori di proposito. Si veda [Più applicazioni con un solo change](releases.md#più-applicazioni-con-un-solo-change).

Una versione senza change si può certificare da sola. Le certificazioni firmate restano in fondo alla pagina e non cambiano più. **Tutti i rilasci, con i filtri** apre l'elenco completo: vedi [Rilasci](releases.md).

### Decisioni del gate

**Dettagli tecnici → Decisioni del gate** elenca che cosa ha risposto Regia a ogni pipeline. In cima ci sono i blocchi ancora aperti: quale applicazione, quale versione, in quale ambiente, che cosa manca e quali altre regole dicono no. **Quali sono** apre nomi e codici dei requisiti. Da qui si chiede un override, una deroga o un'eccezione.

Le regole si leggono e si cambiano in **Configurazione → Gate di rilascio**. In alto, per ogni ambiente, sono frasi: «In Produzione non si va se…» e «si va, ma con un avviso, se…». **Cambia** apre quella regola.

Se in un ambiente girano applicazioni ma nessuno ha scritto regole, la pagina lo dice in cima: lì il gate lascia passare tutto. Succede spesso quando lo stesso ambiente ha due nomi, per esempio «prod» nelle regole e «production» nelle pipeline.

## Ambienti

Una riga per prodotto e una colonna per ambiente. In ogni casella le vulnerabilità gravi, la versione, chi lo dice (la pipeline, chi installa, una persona) e da quando. Una versione approvata e non ancora installata si legge nella casella dell'ambiente che la aspetta.

- **I prodotti senza problemi** stanno dietro un pulsante.
- **Gli ambienti temporanei** hanno una tabella loro, con il ramo da cui vengono e la scadenza.
- **Indirizzi e installazioni** è l'elenco di ogni installazione, con indirizzo, esposizione e piattaforma. Che cosa cambia per la sicurezza: [Che cosa si raggiunge da Internet](security-posture.md#che-cosa-si-raggiunge-da-internet).

## Vulnerabilità

Apri **Installazioni con analisi recente** per verificare versioni e fonti. **CVE critiche aperte** distingue le urgenze dalle chiusure storiche e confronta i tempi con una simulazione a 48 ore. Sotto trovi una riga per **intervento**. Una singola modifica può riguardare molte vulnerabilità.

- **da fare**: c'è qualcosa da aggiornare, ricostruire, installare o correggere;
- **correzione disponibile, rilascio in attesa** indica una versione da installare e verificare nelle produzioni ancora esposte.
- **senza correzione**: nessuno ha ancora pubblicato una versione corretta;
- **decisa**: qualcuno ha scritto che non ci riguarda o che si accetta per un periodo.

Si parte da critiche e alte, correzioni disponibili, vulnerabilità sfruttate e rilievi del codice. **Anche medie e basse** mostra il resto. Le singole CVE, le correzioni, le eccezioni, le campagne e le azioni chieste si aprono sopra i gruppi di lavoro: vedi [Vulnerabilità](vulnerabilities.md).

### Non solo librerie

Le librerie vulnerabili sono uno dei tipi di problema. Gli altri stanno nelle stesse pagine e seguono le stesse regole: scadenza, richiesta di correzione, eccezione da approvare, gate, avvisi, grafici e Conformità. Il filtro **Tipo** ne lascia uno solo.

| Tipo | Che cosa mostra | Che cosa si fa |
|---|---|---|
| **Librerie** | pacchetto, versione, versione che corregge | si aggiorna il pacchetto |
| **Immagini** | l'immagine di base che porta i pacchetti e i Dockerfile che la usano | si aggiorna l'immagine, una riga per tutte le sue vulnerabilità |
| **Segreti nel codice** | regola, file, riga e se il segreto funziona ancora; il valore non arriva mai a Regia | si revoca, poi si toglie dal codice |
| **Errori nel codice** | regola, file e riga | si corregge il codice |
| **Configurazioni** | che cosa c'è, che cosa serve e in quali punti | si corregge il file; la stessa regola in più punti è una riga sola |
| **Licenze** | la licenza che non va bene e dove | si cambia il componente o si chiede un'eccezione |

- **Un segreto che funziona ancora è urgente a qualunque gravità.** Avvisa la sicurezza e chi risponde dell'applicazione. In **Configurazione → DevSecOps → Vulnerabilità** si dice entro quanti giorni va revocato e se lo si può accettare come rischio; di partenza no.
- **I segreti nei file di prova** stanno in una riga sola per servizio, perché di solito sono finti. Se lo sono, **Falso positivo** li toglie e non tornano più.
- **Nel gate** la regola sui problemi del codice può contare solo i segreti che funzionano ancora.
- **Nei grafici** «Tipo di problema» divide le vulnerabilità per tipo.
- **Chi usa Checkmarx One** porta gli stessi risultati in due modi: dalla pipeline, o da un foglio Excel. Vedi [I risultati di Checkmarx](#i-risultati-di-checkmarx).
- **Li trovano le pipeline**, con un comando solo e strumenti aperti: vedi [Segreti, configurazioni e codice](pipeline-integration.md#segreti-configurazioni-e-codice).

### I risultati di Checkmarx

Regia non si collega a Checkmarx: riceve i suoi risultati e li tratta come quelli di ogni altro strumento. Librerie, immagini, configurazioni, segreti ed errori nel codice prendono scadenza, responsabile, gate, eccezioni e report.

**Dalla pipeline**, quando c'è già una scansione: `regia-ci checkmarx --file results.json`. I dettagli sono in [Pipeline di CI](pipeline-integration.md#risultati-di-checkmarx-one).

**Da un foglio Excel**, senza pipeline: **Vulnerabilità → Elenco completo → Importa da Excel**. Lo vede chi fa sicurezza.

1. Scegli i fogli, anche tutti insieme. Regia li riconosce dalle colonne, non dal nome.
2. Guarda che cosa ha letto: ogni progetto con ramo, data dell'analisi e numero di problemi per tipo. Finché non confermi non scrive niente.
3. Se conosce già il progetto, dice in quale applicazione va. Se non lo conosce, scegli l'applicazione e il nome della parte nuova.

Da sapere:

- **Un foglio nuovo prende il posto di quello prima**, progetto per progetto e tipo per tipo: ciò che non c'è più risulta corretto. Per questo il foglio va scaricato intero, senza filtri. Un progetto che non è nel foglio resta com'è, e un foglio più vecchio non riapre niente. Se un progetto risolve tutti i segreti, nel foglio dei segreti non compare più: Regia non può sapere se è a posto o se non è stato analizzato, quindi gli ultimi si chiudono a mano dal dettaglio.
- **Le scadenze partono dalla data della scansione** scritta nel foglio, non da quando lo importi.
- **Decide Regia.** «Non sfruttabile» in Checkmarx si vede nel dettaglio, ma non chiude il problema: qui serve la conferma di una persona.
- **Il valore dei segreti non entra mai**, nemmeno quando una configurazione contiene una password.
- **La stessa libreria trovata da due strumenti è un problema solo.** Per i pacchetti di sistema delle immagini e per i segreti può invece comparire due volte, perché gli strumenti li chiamano in modo diverso.
- **Un'importazione non vale come pipeline collegata**: in **Collegamenti delle pipeline** quell'applicazione risulta ancora da collegare.

## I pulsanti: Regia coordina, il repository esegue

Un pulsante chiede al repository di fare qualcosa con i suoi permessi e le sue regole: rilanciare la pipeline, ricostruire l'immagine, chiedere o chiudere una proposta, preparare una correzione, spegnere un ambiente temporaneo.

- **Unire una proposta e preparare un rilascio** hanno un permesso a parte: il responsabile dell'applicazione, chi gestisce i rilasci e l'amministratore.
- **Non sono obbligatori.** Si può lavorare sempre fuori da Regia: unire sulla piattaforma, rilasciare dalla pipeline. Gli eventi aggiornano le pagine lo stesso.
- **Se un'azione non è pronta**, al posto del pulsante c'è il collegamento al repository. Le azioni le prepara e le approva la sicurezza in **Configurazione → Regole delle vulnerabilità → Azioni consentite**.

## Dove sono finite le pagine di prima

| Prima | Adesso |
|---|---|
| Panoramica | Da decidere |
| Applicazioni per ambiente | Ambienti |
| Installazioni | Ambienti → Indirizzi e installazioni |
| Vulnerabilità → Aggiornamenti | Sviluppo → Aggiornamenti e immagini |
| Vulnerabilità → per intervento, per applicazione | Vulnerabilità |
| Aderenza pipeline | Configurazione → DevSecOps → Politica → Chi la segue |
| Metriche di consegna | in fondo a Rilasci e certificazioni |

Gli indirizzi vecchi rimandano a quelli nuovi.

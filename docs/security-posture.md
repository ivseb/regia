# Sicurezza in sintesi

La pagina per chi risponde della sicurezza delle applicazioni e non vuole leggere elenchi di codici. Sta in **DevSecOps → Sicurezza in sintesi**. Ogni riga è una cosa da sapere o da decidere; una riga senza niente da dire non compare. Aprendola si vedono le applicazioni, chi ne risponde e che cosa si può fare subito.

| Riga | Che cosa vuol dire | Che cosa si può fare |
|---|---|---|
| Problemi già usati in attacchi | la vulnerabilità è nel catalogo KEV della CISA ed è ancora aperta | sollecitare chi ne risponde, o decidere sulla deroga chiesta |
| Applicazioni da correggere subito | hanno un problema grave e da Internet ci si può arrivare | vedere da dove partire: [Che cosa si raggiunge da Internet](#che-cosa-si-raggiunge-da-internet) |
| Richieste di accettare un rischio | una deroga aspetta una risposta | accettare (anche con una data più vicina), rifiutare, chiedere chiarimenti |
| Problemi dichiarati senza effetti | qualcuno ha detto «non ci riguarda» o «falso positivo» e serve una seconda persona | confermare o dire perché va corretto |
| Versioni senza il via libera | una versione è andata in produzione senza chiedere al gate, o nonostante il no | chiedere spiegazioni, segnare come vista |
| Rischi accettati in scadenza | una deroga scade entro un mese | rinnovare, chiudere, lasciar scadere |
| Applicazioni non controllate del tutto | manca, o è vecchio, un controllo su componenti, codice, password nel codice o prova di attacco | chiedere il controllo |
| Collegamenti che non mandano più dati | i numeri della pagina potrebbero essere vecchi | aprire i collegamenti |
| Problemi corretti in tempo | la quota di ciò che scadeva nel periodo, con dodici mesi di andamento | guardare i numeri |

Se le applicazioni sono più di dieci si vedono le prime: le altre si aprono con **Mostra altre** o si trovano scrivendo il nome.

I filtri (area, applicazioni importanti o tutte, chi le sviluppa, periodo) restano nell'indirizzo e si possono salvare con un nome. Sono **importanti** le applicazioni con criticità critica o alta e quelle che sostengono una funzione critica. Se alcune applicazioni non hanno una criticità, la pagina lo dice.

Una decisione si vede subito e parte dopo sei secondi: fino ad allora si annulla. Chi chiude la pagina prima ha comunque deciso.

## Dalla sintesi alle applicazioni

La sintesi dice quante; la [Mappa e l'elenco delle Applicazioni](devsecops.md#mappa) dicono quali, una per una, in ogni ambiente.

## Il report

**Crea report** ripete ciò che si stava guardando, con gli stessi filtri: si salva in PDF o si apre come foglio di calcolo. **Ricevilo ogni mese** manda un avviso il primo di ogni mese, con il collegamento al report già filtrato.

## Dove usiamo un componente

Quando esce una notizia su un componente, **Dove usiamo…** dice in quali applicazioni c'è. Dice anche di quali applicazioni non si può escludere, perché manca l'elenco dei componenti di qualche parte: «non risulta» non vuol dire «non c'è».

## Che cosa si raggiunge da Internet

Lo stesso problema pesa in modo diverso secondo dove si trova. Un'applicazione aperta a tutti viene prima di una che si usa solo in ufficio. Si apre da **Sicurezza in sintesi → Da Internet**.

**Che cosa è a rischio** disegna i percorsi: parte da Internet, mostra le applicazioni aperte che hanno un problema grave e, sotto, quelle a cui si arriva passando da lì. In cima c'è quella che conviene correggere per prima. Regia segue i collegamenti fra applicazioni già presenti in Architettura, al più tre passaggi, e prosegue solo da un'applicazione con un problema grave.

| Priorità | Quando |
|---|---|
| **Subito** | il problema grave sta proprio in ciò che è aperto a Internet e niente lo ferma; oppure ci si arriva da un'applicazione così, e questa tiene dati delicati, è importante o ha un problema già usato in attacchi |
| **Presto** | qualcosa lo rallenta: una protezione che lo ferma, un accesso riservato, un'applicazione meno importante lungo il percorso. Anche quando non si sa da dove si raggiunge, o quando il problema è già usato in attacchi ma l'applicazione è solo interna |
| **Pianificato** | da Internet non ci si arriva |

Accanto c'è sempre il perché, in parole. Se non si sa da dove si raggiunge un'applicazione, Regia lo dice e non la considera al sicuro. **Vedi che cosa fare** riunisce i fatti, chiede la correzione a chi ne risponde e, se l'intelligenza artificiale è accesa, spiega il caso con **Fatti consigliare** (vedi [Intelligenza artificiale](ai.md#2-livelli-e-funzioni)).

### Che cosa arriva da solo

Chi mette in linea un'applicazione può far dire alla pipeline dove gira, con quale indirizzo e chi la raggiunge ([come si fa](pipeline-integration.md)). Regia si aggiorna a ogni rilascio riuscito e accanto al dato scrive **dalla pipeline**, con il giorno. Una piattaforma mai vista compare da sola in **Dove girano**.

In tre casi decide una persona, in **Da completare**, sotto **L'ultimo rilascio dice altro**:

- qualcuno aveva scritto a mano una cosa diversa;
- l'applicazione risulterebbe meno esposta di prima: una riga in una pipeline non basta a far sparire un rischio;
- passerebbe a una piattaforma protetta, e finora non lo era.

Si risponde **È cambiato** o **Lascia com'è**, per tutto il gruppo; la domanda torna solo se la pipeline dice una cosa nuova. Se il nome della piattaforma è solo un altro modo di chiamarla, **È la stessa piattaforma** lo ricorda per sempre. Le protezioni non arrivano mai dalla pipeline: le dice la sicurezza.

### Completare ciò che manca

**Da completare** riunisce le installazioni simili, per esempio tutte quelle con lo stesso dominio, e propone la risposta quando l'indirizzo o la piattaforma la suggeriscono. Una conferma vale per tutto il gruppo; niente cambia senza conferma. In fondo segnala ciò che non torna, per esempio un'applicazione segnata come isolata che altre usano.

Con molte applicazioni si fa prima da un foglio di calcolo: **Compila da un foglio** scarica un CSV con ciò che si sa già, si riempie ciò che manca e si ricarica. Prima di scrivere, Regia mostra che cosa cambia, quali piattaforme nuove nascono e quali righe non si possono usare, con il motivo. Una cella vuota non cambia niente. Va bene anche un elenco nato altrove, se ha le colonne Applicazione e Ambiente, oppure Indirizzo: una riga senza servizio vale per tutta l'applicazione in quell'ambiente e riempie solo ciò che manca. Le installazioni che Regia non conosce non si aggiungono da qui. Il limite è di 5.000 righe per foglio.

### Dove girano

Una **piattaforma** è il posto dove girano le applicazioni: OpenShift, macchine virtuali, un servizio cloud. Si descrive una volta sola, con chi la fornisce (AWS, Google Cloud, Proxmox, il proprio data center), la zona, chi la aggiorna e quando finisce il supporto; poi si sceglie dall'elenco. Regia non si collega ai fornitori: le informazioni le scrivono le persone o la pipeline. **Vedi che cosa ci gira** elenca le applicazioni con i loro ambienti. Se due nomi indicano la stessa piattaforma, si uniscono da **Modifica**: le pipeline possono continuare a usare il nome di prima.

### Protezioni

Un firewall o un filtro delle richieste web può dare tempo. Conta solo se **blocca** (non se avvisa soltanto) e se qualcuno l'ha **provato** negli ultimi 180 giorni, o nel tempo indicato.

- Da un problema grave si sceglie **Una protezione lo ferma** e si dice come lo si sa. La priorità scende da «Subito» a «Presto» e i giorni per correggere non si accorciano più per l'esposizione. Il problema resta da correggere.
- Un problema già usato in attacchi non si considera mai fermato: chi attacca prova anche ad aggirare la protezione.
- Una protezione può stare davanti a intere piattaforme o a **singole installazioni**, scelte cercando l'applicazione o l'indirizzo.
- Prima che la prova scada, con lo stesso preavviso delle eccezioni (14 giorni se non si cambia), arriva un avviso a chi l'ha fatta; se non fa più sicurezza, a tutti quelli che la fanno. Alla scadenza arriva a tutta la sicurezza. Gli avvisi riguardano solo le protezioni che fermano almeno un problema.
- Quando la prova invecchia, la protezione smette di contare: tornano la priorità e la scadenza di prima. Se nel frattempo si era accettato un rischio per via di quella protezione, la sintesi chiede di decidere di nuovo.

## Da chi arrivano i dati

La sintesi vale quanto i dati che riceve. In **Configurazione → Collegamenti delle pipeline** ogni applicazione sta in un gruppo:

| Gruppo | Che cosa vuol dire |
|---|---|
| Hanno smesso di mandare dati | Arrivavano, e tacciono da più del solito. |
| Ne mandano una parte | Mancano le vulnerabilità o i rilasci, oppure non si sa dove gira in produzione o chi la raggiunge, oppure le vulnerabilità si sono fermate mentre il resto continua. |
| Mai collegate | Non è mai arrivato niente. |
| Mandano tutto | Vulnerabilità e rilasci arrivano, e si sa dove gira. |

«Più del solito» si misura sul ritmo di ogni servizio: il doppio dell'intervallo che copre nove invii su dieci, mai meno di 14 giorni né più di un anno. Con meno di tre giorni di invii non c'è ancora un ritmo e si aspettano 180 giorni. I rilasci da soli non contano come fermi, perché sono irregolari: conta il silenzio di tutto, o delle vulnerabilità. Le applicazioni dei fornitori restano a parte, perché la loro pipeline non è nostra.

Ciò che è facoltativo, come il repository collegato o una scansione ogni settimana, non conta: si trova in [Prepara le vulnerabilità](vulnerability-prep.md), che dà lo stesso giudizio.

Quando un'applicazione smette, l'avviso va una volta sola a chi ne risponde; chi si occupa di sicurezza riceve un riassunto, e la sintesi mostra una riga soltanto se c'è qualcosa di fermo. Chi risponde dell'applicazione è avvisato anche quando la chiave della pipeline sta per scadere o è scaduta, se non ce n'è già un'altra.

La guida **Collega un'applicazione** porta in quattro passi dal nulla al primo invio, e serve anche a completare ciò che manca. La usano chi risponde dell'applicazione, solo per le sue, e chi configura DevSecOps.

## Avvisi su ciò che cambia un rilascio

Entro un quarto d'ora chi risponde dell'applicazione e chi fa sicurezza ricevono un avviso in **Attività** quando:

- **un rilascio apre l'applicazione a Internet**, in qualunque ambiente, anche di prova. Se qualcuno aveva scritto che non è aperta, l'avviso chiede di confermare: lo si fa in «Che cosa si raggiunge da Internet», **Da completare**.
- **una versione va in uso senza il via libera**, dove il gate ha delle regole. L'avviso dice se nessuno l'aveva chiesto o se la risposta era no. Vale la stessa regola della sintesi: una risposta arrivata entro dieci minuti dal rilascio conta, e un'eccezione approvata pure.

Ogni avviso arriva una volta sola. Se nello stesso giro le applicazioni sono più di tre, chi fa sicurezza riceve un solo riassunto con il numero. Un'applicazione riservata si nomina solo a chi la può vedere.

Non arriva un avviso per ciò che si scopre in ritardo: se un'applicazione già rilasciata dice per la prima volta di essere aperta a Internet, lo si legge nella mappa. Lo stesso vale per i rilasci di più di una settimana fa.

## Le mie applicazioni

La pagina di chi risponde di un'applicazione, in **DevSecOps → Le mie applicazioni**: che cosa ha chiesto la sicurezza, che cosa scade e che cosa manca, applicazione per applicazione. La vede chi guida un team proprietario, anche senza il permesso di leggere le vulnerabilità di tutti; serve comunque quello di leggere gli elementi.

A una richiesta di correggere si risponde lì: **Ci penso io**, poi **È corretta ovunque** quando la versione corretta è in uso in tutti gli ambienti, oppure **Serve più tempo**. Che sia davvero corretta lo dice il controllo successivo. Ciò che è già fatto o aspetta qualcun altro sta in **Fatte, in attesa o chiuse**. Come si segue una richiesta dall'inizio alla fine è in [Azioni](devsecops.md#azioni).

Gli avvisi e le domande della sicurezza arrivano al referente del team. Se il team non ne ha uno, arrivano a tutti i suoi componenti di oggi; se l'applicazione non ha un team, solo a chi aveva chiesto l'eccezione.

## Quanto essere severi

In **Configurazione → Regole delle vulnerabilità**, scheda «Scadenze», tre livelli pronti riempiono le regole: **Prudente**, **Equilibrato**, **Essenziale**. Prima di salvare si vede quante vulnerabilità di oggi risulterebbero scadute. Poi si può cambiare ogni valore. Nelle organizzazioni che c'erano già non cambia niente finché qualcuno non salva.

- **Problemi già usati in attacchi**: giorni per correggere, contati da quando si sa. Vale la data più vicina fra questa e quella della tabella.
- **Elenchi pubblici**: con «Regia controlla da sola quali problemi sono usati in attacchi reali» non serve che lo dica l'analisi. Vedi [sotto](#i-problemi-usati-in-attacchi).
- **Seconda persona**: da una gravità in su, «non ci riguarda» e «falso positivo» aspettano la conferma di un'altra persona della sicurezza. Fino alla conferma il problema resta aperto, la scadenza corre e il gate lo conta. Se la seconda persona non è d'accordo, scrive perché e chi l'ha dichiarato riceve un avviso. La regola vale per ciò che si dichiara da quando è accesa.

Nel gate di rilascio la regola **Rilievi del codice** ferma una versione con password nel codice, difetti gravi, configurazioni insicure o licenze non ammesse. Guarda l'analisi di quella versione o dello stesso commit, mai quella di un altro. Con «Se questa versione non è stata analizzata» un'analisi mancante non passa inosservata.

## I problemi usati in attacchi

Un problema grave che nessuno usa può aspettare; uno meno grave già usato per attaccare no. Regia lo sa in due modi: glielo dice l'analisi, oppure lo controlla da sola.

Per farglielo controllare: **Configurazione → Regole delle vulnerabilità**, scheda «Scadenze». È spento finché qualcuno non lo accende. Regia legge ogni sei ore due elenchi pubblici: il catalogo dei problemi usati in attacchi della CISA (KEV) e le probabilità che un problema lo diventi (EPSS).

- Un problema che è nell'elenco va in cima. Se in «Problemi già usati in attacchi: correggere entro» c'è un numero di giorni, la sua scadenza si accorcia e si conta da quel momento; se è vuoto resta quella della tabella. Nella sua storia resta scritto perché. Se l'elenco dice che lo usa anche chi blocca i dati per chiedere un riscatto, la sintesi lo dice.
- Chi risponde dell'applicazione e chi fa sicurezza ricevono un avviso, una volta per problema. Se riguarda più di tre applicazioni insieme, la sicurezza riceve un solo avviso con il numero.
- Se il rischio era stato accettato, l'accettazione resta valida, ma l'avviso dice che la decisione va rivista e la sintesi lo mette fra i rischi da rivedere, anche se la scadenza è lontana.
- La probabilità è un'informazione: non cambia le scadenze.
- Un problema segnato resta segnato, anche se esce dall'elenco o se si spegne il controllo.

Regia scarica gli elenchi interi e li confronta in casa: fuori non esce niente su quali problemi avete. Se un elenco non si raggiunge o arriva incompleto vale l'ultimo buono, Regia riprova ogni ora e la configurazione dice che cosa non va.

Per chi gestisce il server: gli indirizzi sono `www.cisa.gov` e `epss.empiricalsecurity.com`, attraverso `REGIA_CONNECTOR_PROXY` se c'è. In una rete chiusa si può tenere una copia dei due file all'interno e indicarla con `REGIA_EXPLOITED_LIST_URL` e `REGIA_EXPLOIT_SCORES_URL` (con `REGIA_CONNECTOR_ALLOW_PRIVATE`). Vedi [Configurazione](configuration.md#connettori).

## Chi vede e chi decide

| Chi | Che cosa |
|---|---|
| Chi legge le vulnerabilità (`vuln.read`) | la sintesi, la ricerca di un componente e il report |
| Sicurezza (`devsecops.vuln`) | anche solleciti, domande, «Ho visto» e la conferma da seconda persona, mai su ciò che ha dichiarato |
| Sicurezza (`devsecops.vuln`) | le protezioni: aggiungerle, provarle, dire quali problemi fermano |
| Chi governa i rilasci (`release.manage`) e la sicurezza | le piattaforme e ciò che manca in «Da completare» |
| Chi è indicato per approvare le deroghe | la decisione, dalla sintesi se la vede o da «Da fare» |
| Chi guida il team proprietario | «Le mie applicazioni», le risposte e i passi di ciò che gli è stato chiesto |
| Amministratore dell'organizzazione | tutto, «d'ufficio» con la motivazione: vedi [L'amministratore agisce d'ufficio](admin-ex-officio.md) |

Le applicazioni riservate compaiono solo a chi le può vedere, anche nei numeri.

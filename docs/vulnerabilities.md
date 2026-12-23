# Vulnerabilità: dal triage al rilascio

Come si lavora sulle vulnerabilità in Regia, dopo che la pipeline le ha mandate. La pagina è **DevSecOps → Dettagli tecnici → Vulnerabilità**. Ogni vulnerabilità ha una riga per servizio e componente, qualunque scanner l'abbia trovata, e una scadenza che dipende dalla gravità e dalla criticità dell'applicazione, ed è più corta se il servizio ha un'installazione esposta su Internet (le regole sono in **Configurazione → Regole delle vulnerabilità**).

Il percorso in cinque passi: **ci riguarda?** (triage) → **correggere** (correzioni giudicate) → **farlo fare al CI** (azioni consentite) → **tenere le dipendenze in ordine** (Renovate) → **la stessa CVE su tanti servizi** (campagne). Per mettere in condizione un parco di applicazioni c'è [Prepara le vulnerabilità](vulnerability-prep.md).

## Come leggere la pagina

Scegli origine e applicazione. In alto trovi due pulsanti con contatori. Aprili per vedere le righe che compongono ciascun numero.

| Domanda | Dove guardare | Unità |
|---|---|---|
| Che cosa gira e che prove ne abbiamo? | **Installazioni con analisi recente** | Una versione confermata per servizio e ambiente |
| Quali criticità richiedono attenzione? | **Rilievi critici aperti** | Un rilievo per servizio e componente, anche se compare in più produzioni |
| Quale intervento fare? | **Tutto il lavoro**, in attesa di rilascio o decisioni | Una CVE per servizio, anche quando compare in più gruppi |

Nei gruppi di lavoro le CVE di due servizi diversi contano due volte. Una riga può comprendere più CVE. Quando la stessa CVE compare in più gruppi dello stesso servizio, il totale la conta una volta nella prima categoria applicabile fra **da fare**, **senza correzione**, **in attesa di rilascio** e **decisa**. I rilievi del codice, della configurazione, dei segreti e delle licenze contano singolarmente.

La vista iniziale comprende alte e critiche, le correzioni disponibili, i rilievi del codice e le vulnerabilità sfruttate. Per questo una media con una correzione pronta è già visibile. **Anche medie e basse** include gli altri interventi. La scelta vale per i gruppi di lavoro. Aprendo una CVE si vedono tutti i servizi e le installazioni in cui compare, anche quando provieni da un filtro più ristretto.

### Assegnare un caso con un ticket esterno

1. In **Per CVE** apri la vulnerabilità e individua il servizio interessato. Nella colonna del team scegli **Definisci incarico** anche se manca un piano di lavoro. Se il titolare è assente o ci sono più candidati la scelta rimane esplicita.
2. Seleziona un titolare e un sostituto diversi e attivi. Descrivi l’azione verificabile, ad esempio «Confermare con il fornitore la finestra di installazione della versione 1.2.3». Se disponibili, indica il ticket o il change esterno con codice o collegamento HTTPS privo di credenziali, parametri e frammenti.
3. Confermando, il titolare prende in carico il singolo rilievo. Il sostituto rimane un riferimento e non subentra automaticamente. Regia registra la revisione e lascia invariato il sistema esterno.
4. Se una riassegnazione collettiva cambia il titolare o una persona non è più attiva, verifica l’incarico e aggiornalo. In caso di modifica contemporanea ricarica la scheda prima di decidere.

Per risalire dal rilascio alle CVE ancora presenti, consulta [Prove per artefatto e recupero degli invii](test-artifacts.md).

### Verificare un ambiente

1. Apri **Installazioni con analisi recente**. Controlla versione, ambiente e ora dell'ultimo deploy riuscito. L'elenco esclude gli ambienti ignorati, temporanei e dismessi.
2. Seleziona **Solo installazioni da verificare**. Distingui il servizio senza report dalla versione senza analisi. Quando ci sono più scanner, controlla il report più recente di ciascuno sulla versione installata. Una fonte con data futura o più vecchia della soglia operativa di otto giorni richiede verifica.
3. Leggi il ritardo fra l'ora dichiarata dalla fonte e l'arrivo in Regia. L'avviso oltre 48 ore segnala che un'analisi può essere ancora recente per il controllo settimanale e troppo vecchia per una verifica di due giorni. I report contano anche le segnalazioni oggetto di una decisione.
4. Apri la CVE e confronta stato, responsabile e versioni ancora esposte. Una deroga resta visibile con la sua data. Una correzione presente solo in collaudo lascia il caso aperto in produzione. Dopo un ritorno alla versione vulnerabile, il caso chiuso automaticamente si riapre con la prima rilevazione originaria.
5. Se è prevista una versione corretta, controlla dove gira già. Per un piano collegato allo stesso servizio e alla stessa versione, la riga mostra esecutore e sostituto quando configurati. Un avviso indica se la data di rilascio supera lo SLA o il riferimento simulato. Dal dettaglio di un rilascio, **Sicurezza di questa versione** apre i rilievi del servizio. Rivedi il filtro ambiente prima di confrontare le esposizioni.

Per chiudere automaticamente, il rilievo deve essere assente dai report correnti e lo scanner originario deve aver verificato le versioni seguite in produzione. Fino alla conferma di un deploy conta anche la versione precedentemente installata. Se la fonte cambia, chiedi una verifica al team di sicurezza. Una scansione negativa descrive la copertura di quella fonte e di quella versione.

### Confrontare tempi e prove

La simulazione usa **48 ore consecutive dalla prima rilevazione**, incluse le ultime 12 ore evidenziate come *in scadenza*. La soglia esatta è ancora in termine. Ogni ritardo successivo è fuori termine. Lo SLA configurato per ciascun rilievo rimane visibile a parte.

- Gli aperti si suddividono in *in termine*, *in scadenza* e *in ritardo*. **Aperti senza prova recente** seleziona un sottoinsieme già incluso. Manca una produzione nota o la conferma recente dello scanner originario su almeno una versione produttiva.
- Le deroghe costituiscono un insieme separato. La relativa esposizione può persistere.
- Per le critiche risolte o chiuse negli ultimi 90 giorni si confrontano gli istanti esatti della prima rilevazione e della chiusura. Apri **Entro 48 h** per il numeratore, **Chiusi o risolti** per il denominatore. Le prove sulle installazioni descrivono la situazione attuale. Una chiusura dichiarata manualmente può lasciare evidenze da verificare.
- La vista considera i servizi presenti nel pannello. L'elenco completo include anche rilievi manuali privi di servizio. Una segnalazione avverte se il dettaglio delle critiche raggiunge il limite di 5.000 rilievi.

**Da convalidare con Sicurezza ed Esercizio.** Prima di usare questo confronto come misura aziendale, concordare gravità e ambienti inclusi, evento iniziale, calendario, eventuali sospensioni, mitigazioni, deroghe, riaperture, frequenza minima delle fonti ed evidenza necessaria per fermare il conteggio.

## Le viste

| Vista | Cosa mostra |
|---|---|
| **Vulnerabilità** (la pagina) | una riga per intervento, con quante vulnerabilità chiude: vedi [i pannelli](devsecops.md#vulnerabilità) |
| **Elenco completo** | le singole vulnerabilità, con scadenza, gravità, servizio e stato |
| **Cerca una CVE** | una riga per CVE con le applicazioni colpite: prima quelle usate in attacchi nel mondo, poi le scadute. Da qui il triage e le campagne |
| **Correzioni in corso** | i tentativi di correzione con il verdetto e le firme |
| **Campagne** | le campagne aperte e chiuse, con l'avanzamento |
| **Decisioni ed eccezioni** | le eccezioni chieste e le dichiarazioni di triage |
| **Azioni chieste** | le azioni che Regia ha avviato nel CI |

Le viste dopo la prima si aprono dal fondo della pagina. Le pull request dei robot sono in **DevSecOps → Dettagli tecnici → Sviluppo → Aggiornamenti e immagini**.

Il cruscotto in cima si richiude. Mostra, tra l'altro, le correzioni da firmare e ritirate, gli override da togliere e l'**orologio per fase**: il tempo diviso in smistamento, correzione, approvazione e rilascio, con le mediane per team e le critiche chiuse entro 48 ore. Una coda mostra le applicazioni con vulnerabilità e nessun team owner.

I giorni per correggere sono una tabella gravità × criticità dell'applicazione, in **Configurazione → Regole delle vulnerabilità**. Se per una gravità i giorni sono gli stessi per tutte le criticità, si scrivono una volta sola nella colonna **Uguale per tutte** in fondo alla riga: l'editor copia il valore in ogni colonna (il server riceve sempre la tabella intera; la colonna mostra il valore comune e resta vuota se i valori sono diversi). Le criticità hanno il nome scelto dall'organizzazione, se l'ha cambiato ([Campi](fields.md#i-nomi-della-criticità-delle-applicazioni)).

Due segni aiutano a scegliere da dove partire: **Usata in attacchi nel mondo** (la CVE è nel catalogo KEV della CISA: qualcuno l'ha già usata in attacchi reali, non per forza contro di voi) e la **probabilità di attacco** EPSS nei prossimi 30 giorni. Arrivano con i report di grype.

## 1. Triage: ci riguarda?

Prima di correggere ci si chiede se la vulnerabilità ci tocca davvero. Da **Cerca una CVE**, aperta una CVE, **Triage: ci riguarda?**:

- **Non ci riguarda**, con il motivo standard (per esempio «il codice vulnerabile non è raggiungibile») e una nota su come lo sai: la vulnerabilità esce dal lavoro da fare.
- **Ci riguarda: va corretta**: conferma il triage.

La dichiarazione vale per la CVE su un pacchetto o su tutti, su un'applicazione o su tutte, e **anche per i report che arriveranno**: si scrive una volta. Ha sempre una scadenza, al massimo un anno; scaduta o ritirata, le vulnerabilità tornano da correggere da sole. Se più dichiarazioni si sovrappongono, vince la più specifica.

Se la regola della **seconda persona** è accesa, per i problemi sopra la soglia «non ci riguarda» e «falso positivo» hanno effetto solo dopo la conferma di un'altra persona della sicurezza: vedi [Sicurezza in sintesi](security-posture.md#quanto-essere-severi).

Chi la scrive: chi fa sicurezza (permesso «Gestire le vulnerabilità»), ovunque; il referente del team owner, solo per le applicazioni del suo team.

## 2. Correzioni giudicate

Chi prepara la correzione (il correttore del CI, Renovate, una persona) manda a Regia il resoconto del tentativo con `POST /api/v1/devsecops/fix-attempts` ([API](devsecops-api.md#correzione--post-apiv1devsecopsfix-attempts)): quali librerie ha mosso e come, i controlli e le prove prima e dopo, la copertura, le CVE che dichiara corrette.

Regia non rifà il lavoro. Applica la **politica delle correzioni** e dà un **verdetto**:

- **verde**: passa da solo;
- **giallo** e **rosso**: aspettano una firma. Finché manca, il gate di rilascio non lascia passare quella versione.

La politica sta in **Configurazione → Regole delle vulnerabilità → Correzioni: quando serve una firma**. Il verdetto parte da una tabella, strada della correzione per criticità dell'applicazione (in partenza: aggiornare è verde; una nuova versione principale è gialla, tranne sulle applicazioni a bassa criticità; un override è giallo, rosso sulle applicazioni alte e critiche). Poi sale se:

- la copertura scende oltre la soglia (rosso);
- il codice dell'applicazione cambiato supera le righe ammesse (almeno giallo);
- mancano le prove misurate prima e dopo, se la politica le chiede (almeno giallo).

Chi firma: il giallo chi fa sicurezza, oppure anche il referente del team owner se la politica lo dice; il rosso sempre chi fa sicurezza, e con «due firme» due persone diverse.

**Ricontrollo.** Quando arrivano la scansione e lo SBOM della nuova versione, Regia verifica da sé che le CVE dichiarate corrette non ci siano più, che non ne siano comparse di critiche o alte e che le librerie cambiate siano quelle dichiarate.

In **Correzioni in corso**, aperta una correzione (`FX-12`): i motivi del verdetto a parole, la linea del tempo, e i pulsanti **Firma**, **Respingi** (con il perché: il rilascio resta fermo) e **Ritira** (per una correzione che ha rotto qualcosa: il correttore non la rimette in gioco).

**Override da togliere.** Una forzatura di versione (override) che entra nel ramo principale apre un debito: resta aperto finché un resoconto successivo non dice che l'override è stato tolto.

## 3. Azioni consentite: lo fa il CI

Regia può chiedere al CI alcune azioni, mai verso la produzione: **Rilancia l'analisi** e **Prepara la correzione**, più quelle su rami, immagini, proposte e ambienti temporanei ([elenco](devsecops.md#i-pulsanti-regia-coordina-il-repository-esegue)). Le sceglie e le approva la sicurezza in **Configurazione → Regole delle vulnerabilità → Azioni consentite**: file del workflow, ramo, credenziale di avvio, contenuto del file approvato. Come si prepara il CI: [Pipeline di CI](pipeline-integration.md#5-rilancia-lanalisi-e-prepara-la-correzione).

I pulsanti compaiono nel dettaglio della vulnerabilità, nella vista per CVE, nelle campagne e nell'elenco dei servizi di DevSecOps. Li usano il team dell'applicazione, la sicurezza e il fornitore sulle applicazioni che gli sono affidate (dal portale del fornitore). La vista **Azioni chieste** tiene la cronologia: in verifica, in corso, riuscita, fallita, bloccata, respinta, con il motivo e il link all'esecuzione.

Un servizio che non esiste più (per esempio un nome sbagliato che compare tra i file che Regia non è riuscita a leggere) si toglie da **Configurazione → DevSecOps → Servizi e applicazioni** con **Archivia**: sparisce da questa verifica e dagli altri elenchi, lo storico resta, e si può **Ripristinare** dal gruppo «Servizi archiviati». Se la pipeline continua a inviare dati, i dati si registrano e il servizio resta archiviato.

La stessa richiesta ripetuta mentre è in corso, o poco dopo una riuscita, ritrova quella esistente. Oltre i limiti all'ora (per servizio e per organizzazione) la richiesta è respinta con il motivo.

## 4. Renovate governato

Le regole di Renovate (giorni di stabilità, cosa si unisce da sé, orari, versioni principali con un sì, niente override, pacchetti sotto correzione fermi) stanno in **Configurazione → Regole delle vulnerabilità → Renovate**. Da lì Regia genera il `renovate.json` di ogni servizio e lo propone con una pull request. La guida completa: [Renovate](renovate-integration.md).

In **DevSecOps → Dettagli tecnici → Sviluppo → Aggiornamenti e immagini** ci sono le proposte di Renovate, Dependabot e degli autori configurati nei connettori: chi le apre, quante sono importanti e quante piccole, quali pacchetti toccano. Una proposta ferma perché le prove non passano, o pronta da unire, compare anche in **Da decidere**.

## 5. Campagne

Quando la stessa CVE tocca tanti servizi, chi fa sicurezza apre una **campagna** da **Cerca una CVE** con **Apri una campagna**:

- **nome**, **responsabile** e **scadenza** con ora locale. La proposta usa il termine più vicino tra gli SLA dei rilievi da coordinare e, per ogni critica, il confronto a 48 ore dalla prima rilevazione. Anche un termine già trascorso rimane visibile. In assenza di entrambi i riferimenti vengono proposti 14 giorni.
- una **ricetta** riusabile per lo stesso pacchetto: la versione sicura, la strada consigliata (aggiornare il file dei lock, la dipendenza diretta, la libreria che la usa, una nuova versione principale, override, immagine di base, pacchetti del sistema operativo, togliere la dipendenza) e le note per i team;
- se serve, la **libreria interna a monte**: i servizi che la usano aspettano che sia corretta lei.

Entrano le vulnerabilità aperte; quelle «non ci riguarda» e con eccezione restano fuori. Lo stato di ogni servizio si calcola da solo da vulnerabilità, correzioni e rilasci: da fare, correzione in corso, pronta da firmare, rilasciata, non ci riguarda, eccezione, aspetta il monte, in ritardo. Sono segnalate le correzioni con una strada più invasiva della ricetta. Quando le automazioni sono abilitate e consentite, il servizio offre **Prepara la correzione**.

Esempio. Una critica rilevata lunedì alle 08:00 entra in campagna martedì alle 20:00. Se lo SLA individuale è più lungo, la proposta è mercoledì alle 08:00. Restano 12 ore. Una ripianificazione conserva il termine iniziale della campagna e il riferimento calcolato all'apertura. I termini dei rilievi restano indipendenti. Per le campagne storiche la data iniziale è disponibile solo se attestata nell'evento di apertura.

La campagna si chiude dalla vista **Campagne**, con una nota se non è completa.

## Chi fa cosa

| Chi | Cosa |
|---|---|
| Sicurezza (`devsecops.vuln`: ruoli «Responsabile DevSecOps», «Sicurezza operativa») | triage ovunque, firme, campagne, azioni consentite, regole di Renovate, chiusura anche delle critiche |
| Configurazione DevSecOps (`devsecops.admin`) | tempi per correggere, gate di rilascio, politica della pipeline |
| Referente del team owner | triage e, se la politica lo dice, firma del giallo per le applicazioni del suo team |
| Team dell'applicazione | Rilancia l'analisi e Prepara la correzione sulle sue applicazioni |
| Fornitore | le azioni consentite sulle applicazioni affidate, dal portale del fornitore |
| Amministratore dell'organizzazione | tutto, «d'ufficio» con la motivazione: vedi [L'amministratore agisce d'ufficio](admin-ex-officio.md) |

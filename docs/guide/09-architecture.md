# Architettura: catalogo, dipendenze e diagrammi

*Capitolo 9 · Video 2:52 · per architetti e responsabili tecnici che devono sapere «che cosa si rompe se si ferma questo sistema»*

[![Guarda il video: Architettura: catalogo, dipendenze e diagrammi (2:52)](video/09-architecture.it.jpg)](video/09-architecture.it.mp4)

## In questo capitolo

- Registrare una nuova applicazione nel catalogo.
- Dichiarare chi dipende da chi: chiamate alle API, dati letti, servizi usati.
- Fare l'analisi d'impatto sulla Mappa: chi risente di un fermo.
- Generare un C4, progettare una variante e confrontarla con il catalogo.

## Prima di cominciare

- Serve il modulo Architettura attivo e il permesso di modificare l'architettura (nei dati di esempio: l'architetto, `arch`). Chi non può modificare vede le pagine ma non i pulsanti di creazione.
- Nel catalogo devono esistere già le applicazioni con cui si collega la nuova. Nell'esempio: «App mobile clienti» e «Modulo pagamenti».
- Per aggiungere un database a un diagramma serve almeno una tecnologia di categoria «database» nel catalogo delle tecnologie (nell'esempio c'è PostgreSQL).

## Orientarsi in Architettura

L'area si apre sulla **Mappa**: un riquadro per ogni asset logico, dentro le applicazioni che lo compongono, le linee fra chi parla con chi e i servizi esterni. Un clic su un'applicazione dice che cosa fa, con che tecnologie gira, chi ne risponde e con chi parla; **Se si ferma, chi ne risente?** colora in rosso chi subirebbe il fermo. I colori possono mostrare la criticità, la fine del supporto delle tecnologie, chi raggiunge l'applicazione, chi ne risponde o che cosa se ne vuole fare. Con più di 150 applicazioni le linee si vedono solo per quella scelta: cercala con **Trova** e la mappa ci si avvicina. Se le applicazioni senza asset logico sono molte, i riquadri si dividono per team.

Accanto ci sono **Applicazioni** (l'elenco, con i filtri che contano, la ricerca e i gruppi), **Asset logici** (i prodotti e i servizi che l'azienda conosce, ognuno con le applicazioni che lo fanno funzionare) e **Servizi esterni**. Le altre pagine (dipendenze, capability, diagrammi, razionalizzazione, continuità, team, impostazioni) stanno in **Altre viste**.

### La pagina di un'applicazione

- **Scheda**: che cosa fa, con che tecnologie gira, la documentazione collegata, con chi parla, che cosa c'è da sistemare, chi ne risponde e quanto conta. Ogni voce si cambia dove si legge, con **Cambia**.
- **Lavori**: progetti, richieste e incidenti che la toccano adesso.
- **Codice e rilasci**: repository, versione in produzione, pipeline, qualità del codice.
- **Sicurezza e continuità**: vulnerabilità, rischi, norme e tempi di ripartenza.

A destra, **Adesso** riassume in poche righe ciò che le altre aree sanno dell'applicazione; ogni riga apre la scheda che la racconta. Il video è stato girato prima di questo riordino: i passi sono gli stessi, alcune pagine si aprono da un altro punto.

## Il caso

Demo S.p.A. è una banca. Vuole offrire ai clienti i «Bonifici istantanei nell'app mobile»: usciranno con il rilascio «App mobile 3.2.0». I bonifici passeranno da un nuovo componente, il «Gateway bonifici istantanei».

Prima di toccare i pagamenti, l'architetto Elena Conti deve rispondere a una domanda semplice: se il gateway si ferma, chi ne risente? In una banca la risposta decide le prove da fare, gli avvisi ai clienti e il piano di emergenza. Elena non vuole rispondere a memoria: vuole che la risposta stia in Regia, aggiornata, così la trova anche chi arriva dopo di lei.

Elena registra il gateway, dichiara le dipendenze, valuta l’impatto sulla mappa e genera un C4. Poi prova ad aggiungere un servizio di avvisi in una variante.

## Che cosa si vede nel video, passo per passo

### 1. Il catalogo

**1. Elena apre Architettura.**

- Chi: Elena Conti (architetto).
- Dove: Voce «Architettura» del menu, scheda «Applicazioni».
- Che cosa: L'elenco delle applicazioni: che cosa fanno, chi ne risponde, con che tecnologie girano, con quante altre parlano. Il gateway non c'è.
- La mappa e il diagramma C4 derivano dalle applicazioni e dalle relazioni del catalogo.
- Dopo: Niente cambia: è il punto di partenza.

In **Altre viste → Capability** apri **Matrice delle responsabilità e della copertura diretta**. Cerca la funzione aziendale e le applicazioni che la supportano direttamente. In **Applicazioni** apri **Controlla i dati del catalogo** e verifica con i team eventuali referenti o dipendenze mancanti. In **Asset logici** controlla quali applicazioni fanno parte dello stesso servizio. Se manca un legame in mappa, lascia l’area **Da valutare** nella [richiesta](02-requests.md) finché il team non conferma l’impatto.

**2. Preme «Nuova applicazione».**

- Chi: Elena.
- Dove: Pulsante «Nuova applicazione» sopra la tabella (c'è solo per chi può modificare l'architettura).
- Che cosa: Si apre un modulo con nome, codice, team owner, criticità, tipi di dati e funzione critica.
- Perché: Registrare prima di collegare: un legame ha bisogno di due elementi che esistano.
- Dopo: Il modulo resta aperto sopra la tabella.

**3. Scrive nome e codice.**

- Chi: Elena.
- Dove: Campi «Nome» e «Codice».
- Che cosa: Nome: «Gateway bonifici istantanei». Codice: GW-BIST.
- Perché: Il codice è breve e lo si riconosce ovunque, anche in mappa; deve essere unico tra le applicazioni.
- Dopo: Nulla ancora: si salva alla fine.

**4. Sceglie la criticità e la funzione critica.**

- Chi: Elena.
- Dove: Selettore «Criticità» e casella «Funzione critica (DORA)».
- Che cosa: Criticità «critica» e casella spuntata.
- Perché: Il gateway muove i soldi dei clienti: la criticità e il segno DORA compaiono sulla mappa e nei filtri, e fanno distinguere ciò che conta di più.
- Dopo: Nulla ancora.

**5. Preme «Crea».**

- Chi: Elena.
- Dove: Pulsante «Crea».
- Che cosa: Il modulo si chiude e la riga del gateway compare in tabella.
- Perché: Il catalogo è la fonte unica: da ora l'applicazione si può collegare.
- Dopo: L'applicazione ha una chiave assegnata dal sistema e la fase «Attiva»; non ha team né legami.

#### I servizi che non sono vostri

Il catalogo contiene ciò che gira da voi. Ciò che gira da altri sta nella scheda **Servizi esterni**: servizi in abbonamento, servizi che le applicazioni chiamano, codice di altri nelle pagine dei siti. Ogni riga dice che dati vede, chi ne risponde, chi lo usa e che cosa manca. La guida è in [Servizi esterni](../devsecops.md#servizi-esterni). Questa scheda non è nel video.

### 2. Le dipendenze

**6. Apre «Dipendenze» e preme «Nuova dipendenza».**

- Chi: Elena.
- Dove: «Altre viste» → «Dipendenze», pulsante «Nuova dipendenza». Un legame si aggiunge anche dalla scheda dell'applicazione, in «Con chi parla».
- Che cosa: Si apre il modulo con Origine, Relazione e Destinazione.
- Perché: Una dipendenza dice chi usa chi: l'analisi d'impatto segue questo verso.
- Dopo: Nulla ancora.

**7. Primo legame: l'app chiama il gateway.**

- Chi: Elena.
- Dove: Campi «Origine», «Relazione», «Destinazione», poi «Aggiungi».
- Che cosa: Origine: «App mobile clienti». Relazione: «chiama le API di». Destinazione: «Gateway bonifici istantanei».
- Perché: L'app dei clienti userà le API del gateway: un fermo del gateway arriva fino a loro.
- Dopo: La tabella conta una dipendenza in più.

**8. Secondo legame: il gateway dipende dai pagamenti.**

- Chi: Elena.
- Dove: Stessi campi.
- Che cosa: Origine: «Gateway bonifici istantanei». Relazione: «dipende da». Destinazione: «Modulo pagamenti».
- Perché: Il gateway non muove i soldi da solo: appoggia sul modulo pagamenti.
- Dopo: Le due righe nuove sono in tabella, con i nomi cliccabili.

### 3. La mappa e l'impatto

**9. Cerca il gateway sulla mappa.**

- Chi: Elena.
- Dove: Scheda «Mappa», «Rete completa, con capability e fornitori» fra le altre azioni, campo «Trova» (si scrive il nome e si preme Invio).
- Che cosa: Si scrive «Gateway bonifici istantanei».
- Perché: La mappa mostra tutto il catalogo: cercare porta subito sull'elemento che interessa.
- Dopo: Il gateway è in evidenza e si apre il pannello «Analisi d'impatto».

**10. Legge «Cosa dipende da questo elemento».**

- Chi: Elena.
- Dove: Pannello «Analisi d'impatto» a destra.
- Che cosa: L'elenco dice chi risentirebbe di un fermo: l'app mobile clienti, l'asset «App mobile» e le capability di business collegate, ciascuno con la distanza.
- Perché: È la risposta alla domanda iniziale: chi ne risente.
- Dopo: Il pulsante «Scarica CSV» porta l'elenco in una richiesta o in un incidente.

**11. Legge «Da cosa dipende».**

- Chi: Elena.
- Dove: Stesso pannello, sezione sotto.
- Che cosa: Il Modulo pagamenti.
- Perché: Per sapere che cosa serve al gateway per funzionare, non solo chi serve.
- Dopo: Il selettore «Livelli» decide fino a che distanza spingersi.

### 4. Il diagramma C4

**12. Apre «Diagrammi» e sceglie l'applicazione.**

- Chi: Elena.
- Dove: «Altre viste» → «Diagrammi», modulo «Genera da un'applicazione o da un asset».
- Che cosa: Applicazione o asset: «Gateway bonifici istantanei». Livello: «Container».
- Perché: «Container» mostra servizi e database dell'applicazione; «Contesto» i sistemi con cui scambia dati; «Componenti» si genera da un asset logico.
- Dopo: Il livello non ammesso è disattivato e dice perché.

**13. Preme «Genera il diagramma».**

- Chi: Elena.
- Dove: Pulsante «Genera il diagramma».
- Che cosa: Si apre il diagramma: la persona che usa il sistema, il gateway, l'app mobile e il Modulo pagamenti.
- Perché: Regia lo calcola dal catalogo e lo tiene aggiornato; non si disegna.
- Dopo: Esiste un diagramma salvato, riaprendo la stessa scelta si apre questo.

**14. Legge «Da dove vengono i riquadri».**

- Chi: Elena.
- Dove: Riquadro sopra il diagramma.
- Che cosa: Dice quanti dati ha trovato per fonte: due dipendenze, zero servizi DevSecOps, zero database, zero tecnologie.
- Perché: Un diagramma povero non è rotto: nel catalogo mancano dati. Il riquadro dice quali.
- Dopo: Per le fonti a zero ci sono i collegamenti per aggiungere i dati.

**15. Aggiunge un sistema collegato.**

- Chi: Elena.
- Dove: Pannello «Aggiungi dal catalogo» → «Aggiungi un sistema collegato».
- Che cosa: «L'altro sistema»: «IAM / SSO». Protocollo: OIDC. Poi «Aggiungi la dipendenza».
- Perché: Il gateway fa entrare i clienti tramite IAM.
- Dopo: Messaggio «Dipendenza aggiunta: il diagramma è stato ricalcolato.»; IAM è un nuovo riquadro. La dipendenza è nel catalogo, la vedono anche Dipendenze e Mappa.

**16. Aggiunge un database.**

- Chi: Elena.
- Dove: «Aggiungi un database o una tecnologia».
- Che cosa: «Tecnologia»: PostgreSQL. Poi «Aggiungi all'applicazione».
- Perché: I database sono le tecnologie di categoria «database»: nel diagramma sono un riquadro a parte.
- Dopo: Il database compare e la riga «database» del riquadro delle fonti passa da zero a uno.

**17. Il risultato.**

- Chi: Elena.
- Dove: Il diagramma.
- Che cosa: Gateway, IAM, Modulo pagamenti e database.
- Perché: È la risposta per il team e per chi la chiederà tra sei mesi.
- Dopo: Il diagramma resta nel catalogo dei diagrammi.

![Diagramma C4 del gateway e dei sistemi collegati](img/09-architecture.it.jpg)

Usa la mappa per identificare i team da coinvolgere nel [progetto](04-projects.md) e le applicazioni da verificare in caso di [incidente](08-risks-compliance.md).

### 5. Confrontare una variante

Aggiungere IAM e PostgreSQL dal C4 ha aggiornato il catalogo comune. Per discutere un servizio ancora da approvare, Elena usa **Progetta una variante**. La copia contiene i sistemi del C4. Attori e tecnologie restano nella vista originale.

1. In **Origine e confronto** scegli **Progetta**. In **Nome della proposta** scrivi «Avvisi bonifici», premi **Inserisci forma** e poi **Salva**.
2. Scegli **Confronta** e cerca «Avvisi bonifici» in **Differenze rispetto al catalogo**. Le forme e le frecce arancioni restano nel disegno. Puoi mostrare la proposta al team senza cambiare la mappa.
3. Per questa prova fermati al confronto. Se il team approva la modifica, controlla prima se l’applicazione esiste già. Usa **Associa all’esistente** oppure, con i permessi necessari, **Crea nel catalogo**. Per registrare una dipendenza collega entrambi gli estremi al catalogo, verifica il verso e conferma **Registra dipendenza**.

![Confronto fra il catalogo e la proposta Avvisi bonifici](img/09-architecture-variant.it.jpg)

Per ritrovare il disegno dal lavoro, salva la vista e in **Lavoro collegato** indica la chiave della richiesta, del progetto, del work package, del [documento](10-documents.md), del test o del change. Premi **Collega alla vista**. In **Storico della vista**, **Ripristina** crea una nuova versione del disegno. Catalogo e collegamenti al lavoro restano quelli correnti.

## Si può configurare

Il caso mostrato è un esempio: i tipi di legame, le tecnologie e le soglie sono quelli di questa organizzazione, e si cambiano da «Architettura» → «Impostazioni» (visibile solo a chi può modificare l'architettura). Si può configurare:

- **Tipi di relazione** (come «chiama le API di» o «dipende da»): il nome nei due versi, quali tipi di elemento può collegare, la categoria (dipendenza, composizione, capability) e gli attributi (protocollo, criticità, dati scambiati, classificazione dei dati). Se ne possono aggiungere e archiviare.
- **Catalogo delle tecnologie**: nome, versione e categoria (per esempio «database»). Le tecnologie di categoria database compaiono come riquadro a parte nei diagrammi.
- **Soglie di analisi:** i tipi di elemento che sono nodi del grafo, i giorni di preavviso per la fine del supporto e la soglia da cui contare i doppioni tra applicazioni.
- **Ruoli e permessi:** chi può modificare l'architettura e chi solo leggerla.
- Il catalogo si può caricare anche da CSV (applicazioni, dipendenze, capability) con la prova a secco. Per le applicazioni la colonna facoltativa «origine» vale «sviluppata da noi» o «di terze parti».
- **Nomi della criticità:** in **Configurazione → Applicazioni** l'organizzazione chiama come preferisce i quattro livelli (per esempio «Tier 1»…«Tier 4»). I nomi compaiono ovunque; i tempi di correzione delle vulnerabilità e le regole continuano a usare i livelli di sistema ([Campi](../fields.md#i-nomi-della-criticità-delle-applicazioni)).
- **Origine dell'applicazione:** «Sviluppata da noi» (in partenza) o «Di terze parti», cioè software che gestiamo ma non scriviamo (Gitea, Traefik...). Si sceglie alla creazione e dalla scheda, in «Dove sta». Le applicazioni di terze parti portano l'etichetta «Di terze parti» nel catalogo, in «Applicazioni per ambiente» e nelle Vulnerabilità, dove il filtro «Origine» le isola o le nasconde (la scelta resta nel browser). L'inventario dei servizi di un repository infrastrutturale può crearle da solo.

Non si configura, invece, la regola dei diagrammi C4: si ricavano sempre dal catalogo; i legami e le tecnologie si aggiungono al catalogo.

## Buono a sapersi

- Se vuoi solo spostare un elemento o nascondere un attore, salva la vista. Per simulare una dipendenza, disegnala in una variante.
- Il verso della dipendenza conta: «A chiama le API di B» significa che A dipende da B. Quando B si ferma, A ne risente.
- Un'applicazione con dipendenze o richieste collegate non si elimina: si chiude con il suo processo.
- Il codice di un'applicazione eliminata resta riservato e non si riusa.
- Il diagramma «Componenti» si genera solo da un asset logico, il «Container» solo da un'applicazione: l'altro livello è disattivato e dice perché.

## Per approfondire

- [Come funziona Regia](../how-it-works.md): come sono legati gli oggetti.
- [Architettura enterprise: API, dati di esempio e test](../development/enterprise-architecture.md)
- [Continuità operativa](../continuity.md): il blocco di continuità delle applicazioni critiche.
- [Responsabili di configurazione](../config-owners.md): chi può cambiare le impostazioni.

## Capitolo successivo

[Documenti e conoscenza](10-documents.md): la pagina di progetto dei bonifici istantanei, la conferma di lettura del team.

# Rilasci e sicurezza: dalla vulnerabilità critica al rilascio

*Capitolo 6 · Video 4:34 (due video) · per chi segue la sicurezza, per chi gestisce i rilasci e per chi deve capire perché un rilascio è fermo*

[![Guarda il video: Dalla vulnerabilità critica alla correzione (2:13)](video/06-releases-security.it.jpg)](video/06-releases-security.it.mp4)

[![Guarda il video: Pianificazione, certificazione e metriche (2:21)](video/06b-releases.it.jpg)](video/06b-releases.it.mp4)

## In questo capitolo

- Come si vede che cosa chiede una decisione, e come sta tutto ciò che gira, nel Cruscotto.
- Come un'analisi della pipeline diventa lavoro in Regia, con una scadenza e un responsabile.
- Come si prende in carico una vulnerabilità e perché una critica con correzione ferma il rilascio.
- Come si chiede un'eccezione per ciò che non si può correggere, e chi deve approvarla.
- Come si segue la correzione, dal ramo alla produzione.
- Come si pianifica un rilascio, si vedono gli elementi che contiene e si genera la certificazione.
- Come si leggono le metriche di consegna, e quali pipeline seguono la politica dell'organizzazione.

## Prima di cominciare

- Regia non esegue scansioni né build. La pipeline dell'azienda le fa e manda i risultati a Regia (come, in [Pipeline di CI](../pipeline-integration.md)). Quello che vedi qui parte da lì.
- Per la prima parte serve una persona con il permesso sulle vulnerabilità (il ruolo «Sicurezza operativa» o «Responsabile DevSecOps»). Nell'esempio è Giulia Sala.
- Per il rilascio serve il ruolo di sistema «Release manager», che lo concede chi amministra l'organizzazione. Nell'esempio è Irene Fabbri.
- Le eccezioni le approvano le persone indicate dalla politica delle eccezioni: nell'esempio Elena Conti e Federica Gatti.
- Le persone dell'esempio hanno ciascuna il proprio accesso: nel video si cambia persona con una didascalia che lo dice.
- Servono un'applicazione nel catalogo con un servizio collegato e un rilascio in produzione già dichiarato dalla pipeline.

## Il caso

Demo S.p.A. è una banca. Sta per rilasciare «App mobile 3.2.0», la versione dell'app che porta i bonifici istantanei ai clienti. Il rilascio è previsto per il 12 gennaio 2027, dopo il congelamento di fine anno.

I bonifici passano da un servizio, l'API dei pagamenti istantanei, in produzione da dodici giorni alla versione 1.4.0. Il giorno del rilascio era pulita. Le vulnerabilità però si scoprono anche quando il codice non cambia: poche ore fa la pipeline ha analizzato di nuovo la versione che gira e ne ha trovate due. La prima è critica: la libreria `jsonwebtoken` 9.0.2 accetta token falsificati, un attacco già visto nel mondo reale, e la correzione c'è, la 9.0.3. La seconda è alta, nella libreria TLS `libssl3` dell'immagine di base, e non ha ancora nessuna versione corretta.

Giulia Sala, della sicurezza, deve fare tre cose: far correggere la critica entro la scadenza, spiegare al team perché il rilascio è fermo e mettere per iscritto una decisione sulla seconda. Poi Irene Fabbri, release manager, pianifica il rilascio con tutto ciò che contiene e controlla come si comportano le pipeline. In gioco c'è un'app bancaria: un rilascio con una critica aperta non deve uscire, e una decisione presa a voce non basta quando arriva un audit.

## Che cosa si vede nel video, passo per passo

### Prima parte: dall'analisi alla correzione

1. **Giulia apre DevSecOps → Dettagli tecnici.** La prima pagina è «Vista d'insieme»: solo ciò che chiede una decisione a qualcuno, il più urgente per primo. C'è anche l'API dei pagamenti istantanei: aggiornare una libreria chiude una vulnerabilità, e c'è una data entro cui farlo. Nessuno ha scritto niente: i dati sono arrivati dalla pipeline.

2. **Guarda il Cruscotto.** Dice come sta tutto ciò che gira in produzione. In cima ci sono i numeri: vulnerabilità critiche e alte, servizi usciti con un controllo bloccante non passato, servizi fermi da tempo, installazioni da analizzare. Accanto c'è il confronto con una settimana fa; sotto, l'andamento giorno per giorno.

![Cruscotto di produzione e variazioni della settimana](img/06-releases-security.it.jpg)

3. **Preme il numero delle critiche.** La tabella in fondo lascia solo i servizi che lo fanno salire. Uno è `api-pagamenti-istantanei`. Il filtro resta nell'indirizzo, quindi la stessa vista si può mandare a un collega.

4. **Apre la pagina dell'applicazione.** Basta premere il nome del servizio. «Che cosa gira adesso» dice, per ogni ambiente, la versione, da quando, con quale change e chi l'ha approvata. Accanto ci sono le vulnerabilità di oggi e quelle del giorno del rilascio: la 1.4.0 era pulita, e due sono uscite dopo.

5. **Passa a Vulnerabilità.** Qui c'è una riga per ogni cosa da fare, non una per ogni vulnerabilità: un aggiornamento solo può chiuderne molte. La riga dell'API dice «jsonwebtoken, 9.0.2 → 9.0.3» e «Usata in attacchi nel mondo».

6. **Cerca il servizio nell'elenco completo.** «Elenco completo» è in fondo alla pagina e ha le vulnerabilità una per una. Nel campo «Cerca» scrive `api-pagamenti-istantanei`: ne restano due, una critica e una alta.

7. **Apre la critica.** Il dettaglio mostra la correzione («correggi con 9.0.3»), il segno «Usata in attacchi nel mondo», la probabilità di attacco (82%) e il tempo per correggere, lo SLA: 2 giorni per questa critica, 4 per l'alta. I giorni dipendono dalla gravità e da quanto conta l'applicazione.

8. **La prende in carico.** Preme «Prendi in carico». Da quel momento è sua, e la storia della vulnerabilità registra chi e quando.

9. **La assegna.** Preme «Assegna…», sceglie il team «Payments» e la persona «Anna Moretti» e conferma con «Assegna». Il motivo: l'aggiornamento della libreria lo farà Anna.

10. **Vede perché blocca il rilascio.** Apre la scheda «Gate di rilascio» dell'applicazione. Il gate è la domanda che la pipeline fa a Regia prima di installare in produzione. Qui la risposta è «bloccato»: c'è una critica con una correzione disponibile. Giulia lo mostra al team, che così sa che cosa fare per sbloccare.

11. **Passa a quella senza correzione.** Torna nell'elenco e apre la vulnerabilità alta su `libssl3`. Non ha una versione corretta: aspettare non è un piano, serve una decisione scritta.

12. **Chiede l'eccezione.** Preme «Chiedi eccezione», scrive la motivazione (nessuna versione corretta della libreria TLS; i bonifici passano dal gateway, che non la espone), sceglie «Valida fino al» con una data a 45 giorni e preme «Chiedi l'approvazione». Una scadenza c'è sempre, e non può superare il massimo fissato dalla politica.

13. **Vede chi deve approvarla.** Apre «Decisioni ed eccezioni»: la richiesta è «in approvazione», con il nome di chi deve decidere per primo, Elena Conti.

14. **Elena approva.** Ora come Elena Conti, l'architetto: la richiesta è nei suoi «Da fare». Preme «Approva», scrive una nota («il gateway non espone la libreria, da rivedere alla scadenza») e la invia con «Invia». Il passo va a Federica Gatti, la responsabile dei rischi.

15. **Federica firma e l'eccezione entra in vigore.** Lo fa fuori ripresa. Quando hanno firmato entrambe, in «Decisioni ed eccezioni» l'eccezione risulta «in vigore» fino alla data scelta.

16. **La correzione è in un ramo.** Anna fa l'aggiornamento in un ramo del codice e apre una pull request. Nella pagina dell'applicazione, sotto «Rami e modifiche», si legge che il ramo chiude una vulnerabilità rispetto a quello principale, che la pipeline è passata e che la versione di prova, la 1.4.1-rc.1, gira già in staging.

17. **La 1.4.1 va in produzione.** Il ramo si unisce e la pipeline dichiara la versione nuova, con una nuova analisi. In «Che cosa gira adesso» la produzione è alla 1.4.1 e dice «Nessuna grave»: la critica è corretta, l'alta è coperta dall'eccezione.

18. **La critica si chiude da sola.** Nell'elenco completo, in «Chiuse e risolte», Giulia cerca la vulnerabilità: risulta «chiusa automaticamente», perché l'analisi non la trova più. Nessuno ha dovuto ricordarsi di chiuderla.

19. **Configurazione.** L'ultima didascalia lo ricorda: le scadenze e chi approva le eccezioni sono quelle di questa organizzazione, e si cambiano in Configurazione → Regole delle vulnerabilità.

### Seconda parte: il rilascio, la certificazione e le metriche

20. **Irene apre Rilasci dal menu.** Qui ritrova sia le consegne ricevute dalle pipeline sia i piani ancora aperti.

21. **Legge a che punto è un rilascio.** Preparato, approvato e installato sono tre momenti diversi. Sotto ci sono la versione di partenza e quella di arrivo, le vulnerabilità gravi e le prove; accanto, «Che cosa manca».

22. **Pianifica la versione 3.2.0 dell’app mobile.** Inserisce `3.2.0` in **Nome o versione**, sceglie la data dopo il blocco di fine anno e indica applicazione e richiesta. Per coordinare più applicazioni usa un unico change con più rilasci.

23. **Controlla il piano.** Il change dell’esempio riprende la chiave della richiesta. Concorda con il team applicazione, ambiente e versione tecnica prima della consegna. Per un titolo più leggibile puoi cambiare il nome nel dettaglio.

24. **Aggiunge due storie al perimetro.** Confronta gli elementi previsti con l’avanzamento. Una storia conclusa può ancora mancare dal pacchetto. Quando arriva la consegna verifica l’inclusione dichiarata. Se manca la distinta, una chiave nel commit è solo un indizio.

25. **Legge le note di rilascio.** Sul piano sono un’anteprima. Dopo la consegna controlla le voci **Incluso dalla pipeline** o **Confermato a mano**. Le voci **Commit da verificare** restano fuori dalle note finché manca una conferma.

26. **Apre la certificazione.** Dal collegamento della pagina del rilascio. La certificazione raccoglie in un solo documento elementi, test, controlli e decisioni del gate per chi approva il change.

27. **La genera.** Preme «Genera la certificazione». Se mancano elementi o la richiesta del change, Regia chiede conferma con «Genera lo stesso». La versione generata resta com'è, con la sua impronta e il nome di chi l'ha generata; il verdetto dice anche che cosa manca (qui, gli esiti dei test).

28. **Cerca 3.2.0 in Pianificazione.** Confronta il piano con la consegna. Il responsabile può consolidare il perimetro per conservarne il riferimento. Le modifiche successive richiedono i permessi di gestione e un motivo.

![Ricerca della versione in Pianificazione](img/06b-releases.it.jpg)

29. **Segue il collegamento UAT di un componente.** Controlla applicazione, versione e change nei [cicli di test](07-test.md) prima di attribuire l’esito al rilascio. Poi torna alle metriche di consegna per leggere frequenza, tempi e problemi.

30. **Guarda chi segue la politica.** In Configurazione → DevSecOps → Politica, scheda «Chi la segue»: quali controlli ogni pipeline dovrebbe eseguire (test, qualità, segreti, dipendenze, analisi statica, immagine) e quali esegue davvero. Le lacune di oggi diventano i blocchi del gate di domani.

31. **Configurazione.** Anche qui la didascalia finale lo dice: regole del gate, impostazioni dei rilasci e politica sono quelle di questa organizzazione.

### Chi fa che cosa nell'esempio

| Persona | Ruolo | Che cosa fa |
|---|---|---|
| Giulia Sala | Sicurezza | Prende in carico, assegna, chiede l'eccezione, segue la chiusura |
| Anna Moretti | Sviluppo, team Payments | Aggiorna la libreria e rilascia la versione 1.4.1 |
| Elena Conti | Architetto | Prima firma dell'eccezione |
| Federica Gatti | Responsabile dei rischi | Seconda firma dell'eccezione |
| Irene Fabbri | Release manager | Pianifica «App mobile 3.2.0», aggiunge gli elementi, genera la certificazione |
| Paolo Riva | Responsabile del team | Può ricevere la vulnerabilità al posto di Anna: la scelta della persona è libera |

## Si può configurare

Il processo mostrato è quello dell'esempio. In Regia l'organizzazione lo adatta a sé, senza cambiare il codice. Per questo argomento si può cambiare:

- **Tempi di correzione (SLA).** In Configurazione → Regole delle vulnerabilità, scheda «Scadenze»: giorni per gravità e per criticità dell'applicazione, il preavviso, l'assegnazione automatica al team proprietario e le scalate (chi viene avvisato prima e dopo la scadenza). Prima di salvare si vede quante vulnerabilità di oggi risulterebbero scadute.
- **Quanto essere severi.** Nella stessa scheda tre livelli pronti (Prudente, Equilibrato, Essenziale) riempiono le regole. Si può chiedere una seconda persona per dire che un problema grave non conta, e un tempo più corto per i problemi già usati in attacchi. Vedi [Sicurezza in sintesi](../security-posture.md).
- **Eccezioni.** Nella scheda «Eccezioni» della stessa pagina: la durata massima, e chi approva in base al livello di rischio, con uno o più passi in sequenza. Nell'esempio una regola prevede Elena Conti e poi Federica Gatti.
- **Correzioni, azioni in CI e Renovate.** Nelle altre schede: come si preparano le correzioni, quali azioni Regia può avviare nel CI (solo fuori produzione, approvate dalla sicurezza) e la politica degli aggiornamenti automatici. Vedi [Prepara le vulnerabilità](../vulnerability-prep.md).
- **Regole del gate e dei rami.** In Configurazione → Gate di rilascio: per ogni ambiente la modalità (blocca, avvisa, spento) e le regole (vulnerabilità, rilievi del codice, controlli della pipeline, change approvato, finestra di rilascio, requisiti, condizioni libere); chi può approvare un override. Rami e ambienti si descrivono in «Prepara → Ambienti e rami».
- **Politica DevSecOps.** In Configurazione → DevSecOps → Politica: quali controlli deve eseguire ogni pipeline; la scheda «Chi la segue» dice chi li esegue davvero. In Configurazione → DevSecOps anche le sezioni della certificazione e le parole chiave di chiusura.
- **Integrazioni.** GitHub, GitLab e Gitea per leggere repository e pipeline; Sonar per la qualità del codice; ServiceNow per change e incidenti; ALM per i test: [GitHub](../devsecops-github.md), [GitLab](../devsecops-gitlab.md), [Gitea](../devsecops-gitea.md), [Sonar](../devsecops-sonar.md), [ServiceNow](../devsecops-servicenow.md), [ALM](../devsecops-alm.md).
- **Chi configura.** Il permesso «Configurare DevSecOps» (ruolo «Responsabile DevSecOps») permette di cambiare tempi, gate e politica senza essere amministratore: [Responsabili della configurazione](../config-owners.md).

Per allegare al verbale i dati del change, segui [Inserisci nota di rilascio](10-documents.md). Una certificazione identifica la versione esaminata. Se la decisione riguarda una fase di [Deployment](04-projects.md), verifica anche il cancello del progetto.

## Buono a sapersi

- Dove si vede se una cosa chiesta è stata corretta? In **DevSecOps → Azioni**, e nella pagina dell'applicazione sotto «Che cosa è stato chiesto». La chiude il controllo successivo, non chi l'ha corretta.
- Per vedere tutte le applicazioni insieme usa **DevSecOps → Mappa**: da dove si raggiungono, che cosa aggiornare, come stanno in ogni ambiente. **DevSecOps → Applicazioni** mette lo stesso elenco in ordine di scadenza.
- Chi risponde della sicurezza può partire da **DevSecOps → Sicurezza in sintesi**: una riga per ogni cosa da sapere o da decidere, con il report da stampare. Chi risponde di un'applicazione trova il suo elenco in **Le mie applicazioni**.
- Regia non esegue scansioni: se la pipeline non manda niente, non c'è niente da vedere. «Mai analizzata» non vuol dire «pulita».
- I numeri valgono per l'ultima analisi ricevuta, e la pagina ne scrive la data. Per vedere subito le vulnerabilità nuove conviene che la pipeline analizzi ogni giorno le versioni installate.
- Le vulnerabilità con un'eccezione in vigore non si contano tra quelle da affrontare, né nel Cruscotto né nella pagina dell'applicazione. Tornano alla scadenza.
- Una vulnerabilità si chiude da sola solo quando una scansione successiva non la trova più. Altrimenti si segna risolta a mano.
- Chiudere una critica o dichiarare un falso positivo è riservato alla sicurezza; il team può prendere in carico e assegnare.
- Un'eccezione ha sempre una scadenza e va in approvazione: non cambia il dato della vulnerabilità, la accompagna.
- Il gate blocca solo se per quell'ambiente è in modalità «blocca»; all'inizio conviene «avvisa». Un blocco si supera con un override motivato, approvato da una persona diversa da chi lo chiede.
- Pianificare un rilascio non lo fa uscire: lo descrive. Può annullarlo, con un motivo, solo chi ha il ruolo di release manager.
- Una certificazione generata non si modifica: se i dati cambiano si genera una nuova versione.
- L'amministratore dell'organizzazione può fare tutto, sempre «d'ufficio» e con la motivazione registrata.

Se trovi **Architettura della richiesta o del change**, apri la [vista collegata](09-architecture.md) e confronta le dipendenze con il perimetro del rilascio. Una forma proposta può essere ancora da confermare. Verifica la versione effettivamente collaudata nel ciclo di test.

## Se qualcosa non va

- **Non vedo la vulnerabilità che mi aspetto.** Controlla che il servizio sia collegato a un'applicazione (Configurazione → DevSecOps) e che la pipeline abbia mandato la scansione della versione che gira in produzione.
- **I pulsanti sono grigi.** Mancano i permessi: la pagina dice quale ruolo serve e chi può concederlo.
- **Il gate blocca per altri motivi.** Il gate valuta tutte le regole dell'ambiente: apri i motivi uno per uno, ognuno ha il suo collegamento.
- **L'eccezione resta ferma.** Guarda in «Decisioni ed eccezioni» chi deve ancora firmare: chi amministra l'iter può riassegnare il passo fermo, con una motivazione.

## Provalo tu

Dopo il video, ripeti il percorso sui tuoi dati.

1. Apri DevSecOps → Dettagli tecnici → Cruscotto e premi il numero delle vulnerabilità critiche, poi il nome di un servizio: leggi che cosa gira e che cosa è uscito dopo il rilascio.
2. In Vulnerabilità → Elenco completo cerca quel servizio. Prendi in carico la vulnerabilità più vicina alla scadenza e assegnala al team che la deve correggere.
3. Apri la scheda «Gate di rilascio» dell'applicazione e leggi i motivi dell'ambiente di produzione.
4. Se una vulnerabilità non ha correzione, chiedi un'eccezione con motivazione e data di fine.
5. In **Rilasci → Pianificazione** cerca la versione, aggiungi le storie e verifica quali risultano incluse.
6. Genera la certificazione quando gli elementi e la richiesta sono quelli giusti.

## Per approfondire

Per affidare una verifica a un fornitore, segui [Incarichi esterni](../security-testing.md#incarichi-esterni). L’incarico personale ha una scadenza e il rapporto approvato resta disponibile sul change.

- [DevSecOps: i pannelli](../devsecops.md)
- [Vulnerabilità: dal triage al rilascio](../vulnerabilities.md)
- [Prepara le vulnerabilità](../vulnerability-prep.md)
- [Rilasci, note di rilascio e certificazione](../releases.md)
- [Pipeline di CI](../pipeline-integration.md)
- [API DevSecOps per le pipeline](../devsecops-api.md)
- [Approvazioni](../approvals.md)
- [Responsabili della configurazione](../config-owners.md)

## Capitolo successivo

[Capitolo 7: Test](07-test.md)

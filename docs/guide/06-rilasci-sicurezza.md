# Rilasci e sicurezza: dalla vulnerabilità critica al rilascio

*Capitolo 6 · 4 minuti (due video) · per chi segue la sicurezza, per chi gestisce i rilasci e per chi deve capire perché un rilascio è fermo*

[![Guarda il video: Dalla vulnerabilità critica alla correzione (2 min)](video/06-rilasci-sicurezza.it.jpg)](video/06-rilasci-sicurezza.it.mp4)

[![Guarda il video: Pianificazione, certificazione, aderenza e metriche (2 min)](video/06b-rilasci.it.jpg)](video/06b-rilasci.it.mp4)

> **I video sono di prima dei cinque pannelli.** Il percorso è lo stesso, cambia da dove si parte. L'elenco con la ricerca e le schede «Da correggere» e «Chiuse e risolte» si apre dal fondo della pagina **Vulnerabilità**, con «Elenco completo»; le eccezioni con «Decisioni ed eccezioni». L'aderenza delle pipeline è in Configurazione → DevSecOps → Politica, scheda «Chi la segue». Le metriche di consegna si aprono dal fondo di **Rilasci e certificazioni**. Le pagine nuove: [DevSecOps: i cinque pannelli](../devsecops.md).

## In questo capitolo

- Come una scansione della pipeline diventa lavoro in Regia, con una scadenza e un responsabile.
- Come si prende in carico una vulnerabilità e perché una critica con correzione ferma il rilascio.
- Come si chiede un'eccezione per ciò che non si può correggere, e chi deve approvarla.
- Come si pianifica un rilascio, si vedono gli elementi che contiene e si genera la certificazione.
- Come si leggono l'aderenza delle pipeline e le metriche di consegna.

## Prima di cominciare

- Regia non esegue scansioni né build. La pipeline dell'azienda le fa e manda i risultati a Regia (come, in [Pipeline di CI](../integrazione-pipeline.md)). Quello che vedi qui parte da lì.
- Per la prima parte serve una persona con il permesso sulle vulnerabilità (il ruolo «Sicurezza operativa» o «Responsabile DevSecOps»). Nell'esempio è Giulia Sala.
- Per il rilascio serve il ruolo di sistema «Release manager», che lo concede chi amministra l'organizzazione. Nell'esempio è Irene Fabbri.
- Le eccezioni le approvano le persone indicate dalla politica delle eccezioni: nell'esempio Elena Conti e Federica Gatti.
- Le persone dell'esempio hanno ciascuna il proprio accesso: nel video si cambia persona con una didascalia che lo dice.
- Servono un'applicazione nel catalogo con un servizio collegato e un rilascio in produzione già dichiarato dalla pipeline.

## Il caso

Demo S.p.A. è una banca. Sta per rilasciare «App mobile 3.2.0», la versione dell'app che porta i bonifici istantanei ai clienti. Il rilascio è previsto per il 12 gennaio 2027, dopo il congelamento di fine anno.

I bonifici passano da un servizio, l'API dei pagamenti istantanei, già in produzione alla versione 1.4.0. Il venerdì la pipeline la analizza e manda a Regia due ritrovamenti. Il primo è critico: la libreria `jsonwebtoken` 9.0.2 accetta token falsificati, un attacco già visto nel mondo reale, e la correzione c'è, la 9.0.3. Il secondo è alto, nella libreria TLS `libssl3` dell'immagine di base, e non ha ancora nessuna versione corretta.

Giulia Sala, della sicurezza, deve fare tre cose: far correggere la critica entro la scadenza, spiegare al team perché il rilascio è fermo e mettere per iscritto una decisione sulla seconda. Poi Irene Fabbri, release manager, pianifica il rilascio con tutto ciò che contiene e controlla come si comportano le pipeline. In gioco c'è un'app bancaria: un rilascio con una critica aperta non deve uscire, e una decisione presa a voce non basta quando arriva un audit.

## Che cosa si vede nel video, passo per passo

### Prima parte: dalla scansione alla correzione

1. **Giulia apre DevSecOps → Vulnerabilità.** Lo fa dal menu a sinistra, poi dalla scheda «Vulnerabilità» in alto. Il motivo: le vulnerabilità che la pipeline trova nelle versioni in produzione diventano qui lavoro con una scadenza, un team e un percorso fino alla correzione. Nessuno ha digitato niente: i due ritrovamenti sono arrivati dalla scansione.

2. **Cerca il servizio.** Nel campo «Cerca» scrive `api-pagamenti-istantanei`. Così l'elenco e il cruscotto mostrano solo quel servizio: due ritrovamenti, una critica e una alta.
3. **Legge il cruscotto.** In cima contano le vulnerabilità da correggere, quelle oltre la scadenza, quelle in scadenza nei prossimi sette giorni, le eccezioni in vigore e quelle sfruttate davvero. Serve a capire che cosa fare per prima.

4. **Apre la critica.** Clicca sul nome della vulnerabilità. Il dettaglio mostra la correzione («correggi con 9.0.3»), il segno «Sfruttata davvero» con la probabilità di attacco (82%) e la scadenza di correzione, lo SLA: 2 giorni per questa critica, 4 per l'alta. La scadenza esce dalla politica di SLA, che dipende dalla gravità e dalla criticità dell'applicazione.
5. **La prende in carico.** Preme «Prendi in carico». Da quel momento è sua, e la storia della vulnerabilità registra chi e quando.

6. **La assegna.** Preme «Assegna…», sceglie il team «Payments» e la persona «Anna Moretti» e conferma con «Assegna». Il motivo: chi deve fare l'aggiornamento della libreria è Anna, nel suo team. La vulnerabilità passa a «presa in carico» con il suo nome.
7. **Vede perché blocca il rilascio.** Apre la scheda «Gate di rilascio» dell'applicazione. Il gate è la domanda che la pipeline fa a Regia prima del deploy in produzione. Qui la risposta è «bloccato»: la regola sulle vulnerabilità non è soddisfatta, perché c'è una critica con correzione disponibile. Giulia lo mostra al team, che così capisce che cosa deve fare per sbloccare.

8. **Passa a quella senza correzione.** Torna in Vulnerabilità e apre la vulnerabilità alta su `libssl3`. Non ha una versione corretta: aspettare non è un piano, serve una decisione scritta.
9. **Chiede l'eccezione.** Preme «Chiedi eccezione», scrive la motivazione (nessuna versione corretta della libreria TLS; i bonifici passano dal gateway, che non la espone), sceglie «Valida fino al» con una data a 45 giorni e preme «Chiedi l'approvazione». Una scadenza c'è sempre, e non può superare il massimo fissato dalla politica.

10. **Vede chi deve approvarla.** Apre la scheda «Decisioni»: la richiesta compare con la dicitura «in approvazione» e il nome di chi deve decidere, prima Elena Conti.
11. **Elena approva.** Ora come Elena Conti, l'architetto: la richiesta è nei suoi «Da fare». Preme «Approva», scrive una nota («il gateway non espone la libreria, da rivedere alla scadenza») e la invia con «Invia». Il passo passa a Federica Gatti, la responsabile dei rischi.

12. **Federica firma e l'eccezione entra in vigore.** Lo fa fuori ripresa. Quando hanno firmato entrambi, in «Decisioni» l'eccezione risulta «in vigore» fino alla data scelta; la vulnerabilità esce dalle «da correggere» ed entra in «In eccezione».
13. **Arriva la correzione.** Anna rilascia l'aggiornamento: la pipeline dichiara la versione 1.4.1 in produzione e manda una nuova scansione, senza la critica.

14. **La critica si chiude da sola.** In «Chiuse e risolte» Giulia cerca la vulnerabilità: risulta «chiusa automaticamente», perché la scansione non la trova più. Nessuno ha dovuto ricordarsi di chiuderla.

### Seconda parte: il rilascio, l'aderenza e le metriche

15. **Irene apre Rilasci.** Da DevSecOps, scheda «Rilasci». Qui compaiono i rilasci dichiarati dalle pipeline e quelli pianificati a mano.

16. **Pianifica «App mobile 3.2.0».** Preme «Pianifica un rilascio» e compila il modulo: nome «App mobile 3.2.0», data prevista 12/01/2027, applicazione «App mobile clienti» e la richiesta «Bonifici istantanei nell'app mobile». Il motivo: legare il codice che esce al bisogno di business che l'ha chiesto. Preme «Pianifica».
17. **Il rilascio esiste.** La pagina mostra «(pianificato)», la data, chi l'ha pianificato e il change, che è la chiave della richiesta. Quando la pipeline dichiarerà la stessa versione, il rilascio si aggancerà a questo.

18. **Aggiunge gli elementi.** Gli elementi di un rilascio arrivano dai commit che citano la loro chiave. Per quelli che non la citavano Irene preme «Aggiungi elementi», cerca la storia «Conferma con impronta dei bonifici istantanei», scrive il motivo («Il commit non citava la chiave») e preme «Aggiungi». Fa lo stesso con «Ricevuta dei bonifici istantanei nell'app». Ogni elemento conserva chi l'ha aggiunto, quando e perché.
19. **Legge le note di rilascio.** Sotto gli elementi, le note sono costruite da quelli: che cosa esce, in parole leggibili da chi parla con i clienti. Si possono copiare o scaricare in Markdown.

20. **Apre la certificazione.** Dal collegamento della pagina del rilascio. La certificazione raccoglie in un solo documento elementi, test, controlli e decisioni del gate per chi approva il change.
21. **La genera.** Preme «Genera la certificazione». Se mancano elementi o la richiesta del change, Regia chiede conferma con «Genera lo stesso». La versione generata resta com'è, con la sua impronta e il nome di chi l'ha generata; il verdetto dice anche che cosa manca (qui, gli esiti dei test).

22. **Guarda l'aderenza delle pipeline.** In DevSecOps → «Aderenza pipeline»: quali controlli ogni pipeline dovrebbe eseguire (test, qualità, segreti, dipendenze, analisi statica, immagine) e quali esegue davvero. Le lacune di oggi diventano i blocchi del gate di domani.
23. **Guarda le metriche di consegna.** In «Metriche di consegna»: le quattro misure DORA (frequenza di rilascio, tempo di consegna delle modifiche, tasso di fallimento, tempo di ripristino), calcolate da rilasci, controlli e incidenti già in Regia. Ogni numero spiega che cosa ha contato e che cosa manca quando non si può calcolare.

24. **Configurazione.** La didascalia finale lo dice: scadenze, chi approva e regole del gate sono quelle di questa organizzazione e si cambiano in Configurazione.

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

- **Tempi di correzione (SLA).** In Configurazione → Vulnerabilità, scheda «Scadenze»: giorni per gravità e per criticità dell'applicazione, il preavviso, l'assegnazione automatica al team proprietario e le scalate (chi viene avvisato prima e dopo la scadenza). Prima di salvare si vede quante vulnerabilità di oggi risulterebbero scadute.
- **Eccezioni.** Nella scheda «Eccezioni» della stessa pagina: la durata massima, e chi approva in base al livello di rischio, con uno o più passi in sequenza. Nell'esempio una regola prevede Elena Conti e poi Federica Gatti.
- **Correzioni, azioni in CI e Renovate.** Nelle altre schede: come si preparano le correzioni, quali azioni Regia può avviare nel CI (solo fuori produzione, approvate dalla sicurezza) e la politica degli aggiornamenti automatici. Vedi [Prepara le vulnerabilità](../prepara-vulnerabilita.md).
- **Regole del gate e dei rami.** In Configurazione → Gate di rilascio: per ogni ambiente la modalità (blocca, avvisa, spento) e le regole (vulnerabilità, controlli della pipeline, change approvato, finestra di rilascio, requisiti, condizioni libere); chi può approvare un override. Rami e ambienti si descrivono in «Prepara → Ambienti e rami».
- **Politica DevSecOps.** In Configurazione → DevSecOps → Politica: quali controlli deve eseguire ogni pipeline (è la base dell'aderenza); in Configurazione → DevSecOps anche le sezioni della certificazione e le parole chiave di chiusura.
- **Integrazioni.** GitHub, GitLab e Gitea per leggere repository e pipeline; Sonar per la qualità del codice; ServiceNow per change e incidenti; ALM per i test: [GitHub](../devsecops-github.md), [GitLab](../devsecops-gitlab.md), [Gitea](../devsecops-gitea.md), [Sonar](../devsecops-sonar.md), [ServiceNow](../devsecops-servicenow.md), [ALM](../devsecops-alm.md).
- **Chi configura.** Il permesso «Configurare DevSecOps» (ruolo «Responsabile DevSecOps») permette di cambiare tempi, gate e politica senza essere amministratore: [Responsabili della configurazione](../responsabili-configurazione.md).

## Buono a sapersi

- Regia non esegue scansioni: se la pipeline non manda niente, non c'è niente da vedere. «Mai analizzata» non vuol dire «pulita».
- Una vulnerabilità si chiude da sola solo quando una scansione successiva non la trova più. Altrimenti si segna risolta a mano.
- Chiudere una critica o dichiarare un falso positivo è riservato alla sicurezza; il team può prendere in carico e assegnare.
- Un'eccezione ha sempre una scadenza e va in approvazione: non cambia il dato della vulnerabilità, la accompagna.
- Il gate blocca solo se per quell'ambiente è in modalità «blocca»; all'inizio conviene «avvisa». Un blocco si supera con un override motivato, approvato da una persona diversa da chi lo chiede.
- Pianificare un rilascio non lo fa uscire: lo descrive. Può annullarlo, con un motivo, solo chi ha il ruolo di release manager.
- Una certificazione generata non si modifica: se i dati cambiano si genera una nuova versione.
- L'amministratore dell'organizzazione può fare tutto, sempre «d'ufficio» e con la motivazione registrata.

## Se qualcosa non va

- **Non vedo la vulnerabilità che mi aspetto.** Controlla che il servizio sia collegato a un'applicazione (Configurazione → DevSecOps) e che la pipeline abbia mandato la scansione della versione che gira in produzione.
- **I pulsanti sono grigi.** Mancano i permessi: la pagina dice quale ruolo serve e chi può concederlo.
- **Il gate blocca per altri motivi.** Il gate valuta tutte le regole dell'ambiente: apri i motivi uno per uno, ognuno ha il suo collegamento.
- **L'eccezione resta ferma.** Guarda in «Decisioni» chi deve ancora firmare: chi amministra l'iter può riassegnare il passo fermo, con una motivazione.

## Provalo tu

Dopo il video, ripeti il percorso sui tuoi dati.

1. Apri DevSecOps → Vulnerabilità e cerca il nome di un tuo servizio.
2. Prendi in carico la vulnerabilità più vicina alla scadenza e assegnala al team che la deve correggere.
3. Apri la scheda «Gate di rilascio» dell'applicazione e leggi i motivi dell'ambiente di produzione.
4. Se una vulnerabilità non ha correzione, chiedi un'eccezione con motivazione e data di fine.
5. In Rilasci, pianifica il prossimo rilascio e aggiungi gli elementi che i commit non citano.
6. Genera la certificazione quando gli elementi e la richiesta sono quelli giusti.

## Per approfondire

- [DevSecOps: i cinque pannelli](../devsecops.md)
- [Vulnerabilità: dal triage al rilascio](../vulnerabilita.md)
- [Prepara le vulnerabilità](../prepara-vulnerabilita.md)
- [Rilasci, note di rilascio e certificazione](../rilasci.md)
- [Pipeline di CI](../integrazione-pipeline.md)
- [API DevSecOps per le pipeline](../devsecops-api.md)
- [Approvazioni](../approvazioni.md)
- [Responsabili della configurazione](../responsabili-configurazione.md)

## Capitolo successivo

[Capitolo 7: Test](07-test.md)

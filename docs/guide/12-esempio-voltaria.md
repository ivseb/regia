# Un anno di lavoro: l'esempio Voltaria

*Capitolo 12 · 15 minuti · per chi vuole vedere tutto il percorso in un caso solo*

Le 14 schermate d’archivio raccontano un anno nella società fittizia Voltaria. Mostrano i dati del caso e il menu italiano di allora. Questo capitolo è illustrato. Per ripetere i passaggi nell’interfaccia attuale usa i rimandi ai video.

- Parti da [Da fare e ricerca globale](01-primo-sguardo.md) per ritrovare una chiave nel tuo perimetro.
- Confronta uno [scenario di portafoglio](03-portafoglio-budget.md) con il piano approvato. Nel [progetto](04-progetti.md) verifica chi può firmare e chi può svolgere la verifica indipendente.
- Per i requisiti del business controlla l’autore nel piano documentale. Una [bozza privata](10-documenti.md) rimane visibile al solo autore fino alla condivisione.

## Il caso

**Voltaria S.p.A.** è una catena di elettronica di consumo: un sito e-commerce, un'app per i clienti, 120 negozi. Per il 2026 la direzione ha stanziato **6 milioni di euro** per i sistemi informativi. Il business ne chiede più di **9**, con quindici richieste: dal pagamento a rate al checkout all'adeguamento PCI DSS dei pagamenti, dal ritiro in negozio in due ore al rinnovo delle casse.

Il lavoro di Regia, in un anno così, è tenere insieme sei domande:

1. Che cosa chiede il business, e quanto costa?
2. Che cosa entra nei soldi che ci sono, e chi lo decide?
3. Che cosa diventa progetto, e chi ci lavora?
4. Quanto si è speso rispetto a quanto si è fatto?
5. Quello che va in produzione è stato collaudato?
6. Quando qualcosa va storto, resta traccia di che cosa si è fatto?

Le persone del caso:

| Chi | Ruolo | Che cosa fa |
|---|---|---|
| Silvia Caruso | direttrice marketing | chiede, poi approva come sponsor |
| Marco De Luca | demand manager | triage, stima, graduatoria |
| Alberto Vitale | finanza | esercizio, budget, costi |
| Francesca Rinaldi | PMO | approva, tiene il comitato |
| Stefano Colombo | CIO | presiede il comitato |
| Laura Marchetti | project manager | piano, status report, documenti |
| Luca Marini | sviluppatore | board, ore |
| Marta Benedetti | QA | casi e cicli di test |
| Irene Palumbo | rilasci | rilascio e certificazione |
| Tommaso Villa | incidenti | l'incidente del Black Friday |
| Federica Monti | rischi | valuta e tratta |

## 1. La casa: le applicazioni

Prima delle richieste viene il catalogo: su che cosa lavora l'azienda. Voltaria ha caricato da un file CSV le sue quindici applicazioni, ognuna con il team che la possiede, la criticità e il tipo di dati che tratta. Otto sono segnate come funzioni critiche. Da qui in poi ogni richiesta, rilascio, incidente e rischio dice *quale* applicazione tocca, e Regia sa di chi è.

![Il catalogo delle applicazioni di Voltaria: codice, team, criticità, dati, fase](img/voltaria/applicazioni.jpg)

Approfondimento: [capitolo 9, Architettura](09-architettura.md).

## 2. Il business chiede

Silvia Caruso apre dal portale la richiesta **DEM-1 «Pagamento a rate al checkout del sito»**: oggi sopra i 500 euro il carrello viene spesso abbandonato, i concorrenti offrono le rate. Scrive che cosa serve, per chi, il beneficio atteso (circa 6 milioni di ricavi in più) ed entro quando.

Marco De Luca, demand manager, la trova in «Da fare». La prende in carico, indica lo sponsor, chiede ai team coinvolti quanto lavoro è (qui E-commerce Web e Ordini e integrazioni) e compila la valutazione. La pagina della richiesta mostra sempre tre cose: **a che punto è** nel percorso, **che cosa tocca fare adesso** e a chi, **che cosa succede dopo**.

![La richiesta DEM-1: le fasi del percorso, «Cosa faccio adesso», chi è coinvolto, il lavoro che ne nasce](img/voltaria/richiesta.jpg)

Approfondimento: [capitolo 2, Dalla richiesta all'approvazione](02-richieste.md).

## 3. La graduatoria e la linea di taglio

Quindici richieste per 9,5 milioni di stime, 6 milioni disponibili. La pagina **Portafoglio** le mette in ordine: gli obblighi di legge (PCI DSS 4.0, accessibilità) stanno in testa con la loro scadenza; le altre seguono il punteggio della valutazione e il rapporto tra valore e costo. Ogni posizione dice *perché* è lì («sotto DEM-4: non è un obbligo»).

La **linea di taglio** segna fin dove arrivano i soldi. Si sposta a mano per provare uno scenario: che cosa entra se rinvio questa, che cosa esce se aggiungo quella. È la schermata con cui si prepara la discussione in comitato.

![Il portafoglio: budget disponibile, graduatoria con punteggio, stima, scadenza e cumulata, linea di taglio](img/voltaria/graduatoria.jpg)

Approfondimento: [capitolo 3, Portafoglio e budget](03-portafoglio-budget.md).

## 4. Il budget dell'anno

Alberto Vitale, finanza, ha aperto l'esercizio 2026 con un plafond di 6 milioni e lo ha ripartito per area: 2,8 milioni alla rete dei negozi, 1,3 ai sistemi informativi, 1 al marketing, 400 mila alla logistica, 200 mila al servizio clienti, 300 mila di riserva.

Ogni richiesta approvata impegna lo stanziamento della sua area. La pagina mostra per ogni area stanziato, impegnato, speso e residuo, e non nasconde i problemi: qui il residuo del plafond è **negativo di 330 mila euro**, perché il budget del data warehouse (1,1 milioni) è stato approvato senza un'area. Regia lo segnala in cima alla pagina, con il collegamento per sistemarlo.

![Budget per area: plafond, stanziato, impegnato, residuo per ogni area, e l'avviso sul budget senza area](img/voltaria/budget.jpg)

## 5. Chi decide: sponsor, PMO, comitato

Voltaria ha scritto la sua regola in **Chi approva**: fino a 100 mila euro basta lo sponsor; fino a 400 mila servono sponsor e PMO; oltre decide anche il Comitato investimenti. Regia applica la regola da sola: ogni persona trova in «Da fare» solo le decisioni che toccano a lei, con l'importo, il punteggio e la posizione in graduatoria.

Il comitato si tiene in Regia. La seduta del 4 dicembre aveva sei punti all'ordine del giorno. Tre esempi di come è andata:

- **DEM-1, rate al checkout** (650 mila euro): approvata.
- **DEM-5, ritiro in negozio in due ore** (900 mila euro): approvata *con condizioni*. Si parte con un pilota su 20 negozi e un budget ridotto a 600 mila; l'estensione torna in comitato.
- **DEM-7, nuova app con carta fedeltà** (800 mila euro): rinviata, in attesa di un piano unico con il marketing.

Presenze e quorum sono registrati; il verbale si compila dalle decisioni e, una volta approvato, non si modifica più.

![La seduta del comitato: ordine del giorno con le decisioni, presenze e quorum, verbale](img/voltaria/seduta.jpg)

Approfondimento: [capitolo 3, Portafoglio e budget](03-portafoglio-budget.md) e [capitolo 11, Amministrazione](11-amministrazione.md).

## 6. Dalla richiesta al progetto

Con l'approvazione, DEM-1 diventa il progetto **PRJ-16** senza che nessuno lo ricopi: descrizione, sponsor, budget di 650 mila euro e un work package per ciascun team coinvolto arrivano dalla richiesta. Laura Marchetti, la project manager, parte da lì.

La scheda del progetto tiene insieme avanzamento e soldi. In questo momento dice: avanzamento 8%, speso 324 mila euro su 650 mila. Lo stato proposto è **giallo**, e la ragione è scritta: «Budget speso al 50% con lavoro fatto all'8%». È il tipo di segnale che di solito emerge solo a fine trimestre.

![Il progetto PRJ-16: fase, stato proposto con la motivazione, avanzamento, prossima milestone, budget](img/voltaria/progetto.jpg)

Nel caso Voltaria ciascuno di questi team deve realizzare una modifica. Nella [scheda Analisi](02-richieste.md) di una nuova richiesta puoi distinguere anche le sole verifiche, che restano fuori dal piano.

Il piano è un Gantt con le fasi (analisi, realizzazione, collaudo, rilascio), i work package dei team, la milestone «Rate attive in produzione» e la baseline approvata sotto ogni barra, per vedere di quanto ci si è spostati.

![Il piano di PRJ-16: fasi, work package, milestone e baseline](img/voltaria/piano.jpg)

Approfondimento: [capitolo 4, Progetti](04-progetti.md).

## 7. Il lavoro dei team

Il capo del team E-commerce Web accetta il work package e sulla board del team nasce l'epic, con le story sotto: il simulatore della rata nel carrello, la scelta «Paga a rate» tra i metodi di pagamento, l'invio della pratica alla finanziaria, la pagina di esito. Il team lavora come sempre, a sprint; il progetto vede l'avanzamento senza chiedere un report a nessuno.

![La board del team E-commerce Web con lo sprint attivo](img/voltaria/board.jpg)

Luca Marini segna le ore sul foglio settimanale, direttamente sulle story a cui ha lavorato. Con la tariffa del team, quelle ore diventano il costo interno del progetto, accanto alle fatture dei fornitori caricate dalla finanza.

![Il foglio ore della settimana: ore per elemento e per giorno, totale sulla capacità](img/voltaria/ore.jpg)

Approfondimento: [capitolo 5, Il lavoro dei team](05-lavoro-dei-team.md).

## 8. Collaudo e rilascio

Marta Benedetti, QA, scrive il caso **TC-1 «Il cliente sceglie Paga a rate e riceve l'esito approvato»** e apre il ciclo di collaudo della versione 2.14.0 del sito, legato al numero di change. Al terzo passo l'esito della finanziaria non viene letto: il passo fallisce e da lì nasce il bug **WEB-10**, già descritto e già sulla board del team.

![Il ciclo di collaudo: casi pianificati, esito, difetti trovati](img/voltaria/collaudo.jpg)

Irene Palumbo pianifica il rilascio **Sito e-commerce 2.14.0** in produzione per il 15 dicembre: dentro ci sono gli elementi che escono, le note di rilascio si scrivono da sole, e la certificazione raccoglie test e difetti. Chi approva il change vede che c'è un caso fallito e un bug aperto, prima e non dopo.

![Il rilascio 2.14.0: stato, change, elementi contenuti, note di rilascio](img/voltaria/rilascio.jpg)

Approfondimento: [capitolo 7, Test](07-test.md) e [capitolo 6, Rilasci e sicurezza](06-rilasci-sicurezza.md).

**Ripeti oggi la verifica.** In [Rilasci → Pianificazione](06-rilasci-sicurezza.md) cerca 2.14.0. Distingui il lavoro previsto da quello incluso nella consegna. Apri i [test di accettazione](07-test.md) della stessa versione e verifica l’esito di TC-1 e lo stato di WEB-10 prima di usare la certificazione.

## 9. L'incidente del Black Friday

Il 27 novembre alle 9:12 il 38% dei pagamenti con carta va in errore: 4.200 ordini non conclusi in 95 minuti, 310 mila euro di impatto. Tommaso Villa apre l'incidente **INC-1** sull'applicazione Pagamenti.

Regia fa il lavoro di contorno che in quei momenti si dimentica: classifica l'incidente con i criteri dell'organizzazione (clienti coinvolti, durata, impatto economico), vede che le applicazioni toccate trattano dati personali e avvisa il DPO, apre le notifiche con le loro scadenze e non lascia chiudere finché manca il postmortem.

![L'incidente INC-1: fasi, impatto e criteri, avviso al DPO, applicazione collegata](img/voltaria/incidente.jpg)

## 10. Il rischio di sicurezza

Un penetration test trova i numeri di carta in chiaro nei log del servizio Pagamenti. La sicurezza lo segnala; Federica Monti, risk manager, lo valuta sulla matrice: **inerente 20, critico**, oltre la soglia. Sceglie di mitigare, scrive il piano (mascherare i numeri, cancellare i log storici, nuovo test prima del rilascio 2.14.0), indica titolare e scadenza. Il residuo atteso scende a **8, medio**.

Il rischio è collegato all'applicazione Pagamenti e al progetto PCI DSS: chi apre uno dei due lo vede.

![Il rischio RIS-1: fasi, valutazione inerente e residua, trattamento, piano, scadenza](img/voltaria/rischio.jpg)

Approfondimento: [capitolo 8, Rischi, incidenti e conformità](08-rischi-conformita.md).

## 11. La documentazione dei progetti

Ogni progetto del 2026 ha la sua scheda nello spazio **Progetti 2026**: stato, decisioni, punti aperti. Le chiavi scritte nel testo (PRJ-7, RIS-1) diventano collegamenti con titolo e stato, e l'elemento citato mostra a sua volta i documenti che parlano di lui. Le schede scritte altrove si importano da uno zip di file Markdown.

![La scheda di progetto nello spazio Progetti 2026, con i collegamenti a progetto e rischio](img/voltaria/documento.jpg)

Approfondimento: [capitolo 10, Documenti e conoscenza](10-documenti.md).

## Che cosa resta alla fine

Un revisore che entra a fine anno, in sola lettura, ricostruisce tutto senza chiedere a nessuno: chi ha chiesto che cosa, chi l'ha approvato e con quale regola, quanto è costato, che cosa è stato collaudato prima di uscire, come è stato gestito l'incidente. Ogni azione è nel registro di audit, con autore e ora, e la catena delle impronte si può verificare.

## Si può configurare

Quello che hai visto è il modo di lavorare **di Voltaria**, non quello di Regia. Quasi ogni passaggio è una scelta dell'organizzazione, che un amministratore cambia dall'interfaccia senza scrivere codice:

- **Le fasi** di una richiesta, di un progetto, di un rischio o di un incidente, e che cosa serve per passare da una all'altra.
- **Chi approva**: le soglie di 100 e 400 mila euro, i ruoli coinvolti, l'ordine, quando serve il comitato.
- **I comitati**: quali organi esistono, chi vota, il quorum.
- **La valutazione**: i criteri della scorecard e il loro peso nella graduatoria.
- **Il budget**: l'albero delle aree, i periodi, la riserva, le tariffe dei team.
- **I campi e i tipi** di elemento, i ruoli e i permessi, i moduli accesi.
- **I criteri** di classificazione degli incidenti e la matrice dei rischi.

Un'azienda più piccola può avere due fasi e un solo approvatore; una banca può aggiungere i passaggi di conformità. Ogni modifica alle regole si prova prima di pubblicarla («Cosa cambia se pubblichi») e resta nel registro delle modifiche. Come si fa è nel [capitolo 11, Amministrazione](11-amministrazione.md).

## Per approfondire

- [Come funziona Regia](../come-funziona.md): i concetti in una pagina.
- [Approvazioni](../approvazioni.md): le regole di «Chi approva».
- [Guide pratiche](README.md): tutti i capitoli.

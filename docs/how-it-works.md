# Come si collegano le cose

Regia segue una richiesta dall'idea alla produzione. Ogni oggetto nasce dal precedente e ne tiene il collegamento: da qualunque pagina risali alla richiesta che l'ha fatto nascere. Questa pagina mostra lo schema, dice chi usa cosa e spiega le parole.

Nell'app la stessa storia si vede dal vivo: **Come funziona Regia**, in fondo al menu o nel pannello «?», avvia una visita guidata in undici passi su una richiesta vera della demo, DEM-3 «Portale clienti B2B, seconda fase».

## Ritrovare il lavoro

Apri [Da fare](guide/01-first-look.md). **Da dove iniziare** propone fino a tre priorità, dando precedenza alle criticità e agli arretrati. **Come scegliamo le priorità** spiega l’ordine. Le attività in attesa di altri rimangono distinguibili. Per rivedere la coda completa espandi **Mostra tutte** nella sezione che ti interessa.

Con **Ctrl+K** o **⌘K** cerca una chiave o scrivi almeno due caratteri. Scegli un risultato con le frecce e **Invio**. Con **Maiusc+Invio** apri la pagina di ricerca e restringi l’ambito in **Cerca in**. Una persona che entra dal [portale Business](guide/02-requests.md) può avere un menu e un insieme di risultati diversi. Controlla organizzazione, moduli e permessi.

## Dalla decisione al risultato

1. Nel [portafoglio](guide/03-portfolio-budget.md) confronta budget e capacità. Una simulazione permette di valutare uno spostamento e le dipendenze prima di cambiare il piano. Salvare lo scenario conserva l’ipotesi.
2. Dalla richiesta apri il [progetto](guide/04-projects.md), controlla gli impatti e segui i work package fino agli epic dei [team](guide/05-team-work.md). Se la creazione automatica è disattivata, il responsabile può creare il progetto o collegarne uno esistente.
3. Per il [rilascio](releases.md) confronta perimetro previsto, elementi inclusi, test della stessa versione e installazione in produzione. La prima consegna può essere parziale.
4. In **Benefici e risultati** della richiesta confronta il dato iniziale con l’obiettivo e registra la fonte della misura a 30, 60 e 90 giorni. Controlla se la decorrenza è manuale o deriva dalla prima consegna. L’organizzazione può richiedere la firma dello sponsor sulle nuove misure.

## Lo schema

```text
Richiesta
  │  i team competenti danno un parere          → Valutazioni
  │  si valutano le applicazioni coinvolte → solo gli interventi entrano nel piano
  ▼
Approvazione   (sponsor o organo di governo: sì, no, sì con condizioni)
  ▼
Progetto       (il piano del PM)
  │  diviso in work package, uno per team o fornitore
  ▼
Epic e story   (nello spazio del team, sulla board)
  ▼
Commit         (il messaggio cita la chiave della story)
  ▼
Rilascio       (una versione: pubblicata, poi installata negli ambienti)
  ▼
Certificazione (le prove del change: rilasci, test, sicurezza, gate)
```

| passo | che cos'è | chi lo usa | dove lo trovi |
| --- | --- | --- | --- |
| Richiesta | ciò che qualcuno chiede: un progetto, un cambiamento, una spesa | chi chiede, dal portale; il demand manager | Demand → Richieste; Portale |
| Valutazioni | i pareri dei team competenti, con un questionario | sicurezza, architettura, privacy | scheda «Valutazioni» della richiesta, oppure del progetto e del work package; Valutazioni |
| Impatti | quale applicazione cambia e quale team ci lavora | demand manager; responsabili dei team | scheda «Piano» della richiesta |
| Approvazione | la decisione che fa andare avanti la richiesta | sponsor; organi di governo | scheda «Approvazioni»; Da fare; Governance |
| Progetto e work package | il piano: fasi, date, persone, pezzi di lavoro | project manager; PMO | Progetti |
| Epic e story | il lavoro del team, diviso in pezzi piccoli | i team di sviluppo | Delivery → Board dei team, Backlog e sprint |
| Commit | il codice che realizza una story | chi sviluppa, tramite la pipeline | sezione «Codice» della story |
| Rilascio | una versione di un servizio: pubblicata, o già installata in un ambiente | i team; chi gestisce i rilasci | pagina del rilascio; «In produzione dal…» sulla story |
| Certificazione | il documento con le prove di un change | sicurezza, conformità, audit | Certificazione del change |

### Dove stanno le valutazioni: sulla richiesta o sul progetto

Lo schema sopra è il modello classico: le valutazioni si fanno sulla richiesta, prima dell'approvazione. Con il modello **«Demand snello, valutazioni nel progetto»** le cose cambiano:
- nella richiesta si decide solo cosa fare e se c'è budget, con una **stima di massima** di tempi, costi e applicazioni toccate;
- sicurezza, architettura, privacy e compliance si valutano dopo, **sul progetto**: sul progetto nell'insieme e su ogni **work package**, per ciascuna parte di lavoro prevista;
- il progetto passa all'esecuzione quando le valutazioni obbligatorie sono chiuse.

```text
Richiesta  (stima di massima: tempi, costi, applicazioni toccate)
  ▼
Approvazione
  ▼
Progetto   → Valutazioni del progetto (per esempio il parere compliance)
  │  work package → Valutazioni di ogni applicazione (sicurezza, architettura, privacy)
  ▼
Esecuzione (si parte quando le valutazioni obbligatorie sono chiuse)
```

Si sceglie in «Inizia da qui», rispondendo a come volete lavorare. Come passarci e tornare indietro: [Valutazioni](assessments.md).

Accanto a questo filo ci sono i moduli che lo sorvegliano: i **rischi** e i **controlli** di conformità, i **documenti**, i **test** con i loro cicli e il **gate** di rilascio. Si agganciano agli stessi oggetti: un controllo raccoglie le evidenze delle certificazioni, un caso di test verifica una story, un rischio cita la richiesta.

Per i dettagli: [Rilasci e certificazione](releases.md), [Gestione dei test](test-management.md), [Automazioni](automations.md).

## Da dove parte ognuno

- **Chi chiede** apre una richiesta dal portale e ne segue lo stato.
- **Il demand manager** porta la richiesta da una fase all'altra: apre le valutazioni e gli impatti e prepara la decisione.
- **Chi decide**, sponsor o organo, trova le approvazioni in «Da fare».
- **Il project manager** parte dal progetto: piano, work package, milestone, status report.
- **I team** lavorano nel proprio spazio: accettano gli impatti, aprono epic e story, le portano avanti sulla board.
- **Sicurezza e conformità** compilano le valutazioni, guardano il gate e le certificazioni.

Per tutti, ogni giorno, il punto di partenza è **Da fare**: ci trovi ciò che aspetta te, e in testa chi sei per Regia e il prossimo passo.

## Glossario

- **Richiesta.** Ciò che qualcuno chiede all'organizzazione: un progetto, un cambiamento, una spesa. Segue un processo fino alla decisione.
- **Processo.** Il percorso che una richiesta segue: le fasi, i passaggi consentiti, chi li può fare e le regole che scattano.
- **Fase.** Un tratto del processo. La richiesta è sempre in una sola fase; per passare alla successiva servono alcune condizioni.
- **Versione.** Ogni modifica al processo crea una nuova versione. Le richieste già avviate restano sulla versione con cui sono partite.
- **Regola.** Fa succedere qualcosa da sola quando la richiesta entra in una fase, per esempio aprire un parere o assegnare un ruolo.
- **Valutazione.** Il parere di un team competente, con un questionario: dice se la richiesta va bene dal suo punto di vista (sicurezza, architettura, privacy). A seconda del modello scelto sta sulla richiesta o sul progetto e sui suoi work package.
- **Stima di massima.** Nel modello «Demand snello» è la fase della richiesta in cui si stimano a grandi linee tempi, costi e applicazioni toccate, senza valutazioni.
- **Impatto.** La [richiesta](guide/02-requests.md) indica quali applicazioni sono coinvolte. Le aree da valutare o da verificare restano in analisi. Il team stima gli interventi che richiedono lavoro. La motivazione delle esclusioni rimane nello storico.
- **Approvazione.** La decisione di una persona o di un organo (sì, no, sì con condizioni) che serve per entrare in una fase.
- **Organo di governo.** Un comitato che decide con una seduta e un verbale, per esempio il comitato investimenti.
- **Progetto.** Il piano di una richiesta approvata: fasi, date, persone e work package. Lo guida il project manager.
- **Work package.** Un pezzo del progetto affidato a un team o a un fornitore, con date e stima. Se lo fa un team, diventa un epic nel suo spazio.
- **Spazio.** Il posto di lavoro di un team: lì stanno i suoi epic, le story, la board e gli sprint.
- **Epic.** Il lavoro che un team apre nel proprio spazio quando accetta un intervento o il relativo work package. Raccoglie le story che lo realizzano.
- **Story.** Un pezzo di lavoro piccolo e concreto dentro un epic. Quando si chiudono tutte, l'epic è finito.
- **Chiave.** Il nome breve di un elemento, da citare in link, ricerche e messaggi di commit. Le richieste, i progetti, le applicazioni, i controlli, gli incidenti, i rischi, i fornitori e il lavoro dei team (story, bug, task, epic) usano la chiave del loro spazio: `DEM-12`, `PRJ-3`, `WEB-40`. Gli altri tipi standard hanno un prefisso tutto loro e una numerazione propria per organizzazione, così dalla chiave si capisce cosa sono: impatto `IMP`, requisito `REQ`, valutazione `VAL`, deroga `DER`, programma `PRG`, work package `WP`, attività `ATT`, milestone `MS`, richiesta di modifica `CR`, deliverable `DLV`, stato avanzamento lavori `SAL`, BIA `BIA`, capability `CAP`, asset logico `AST`, test di resilienza `TRS`, evidenza `EVI`, sprint `SPR`, caso di test `TC`. I prefissi sono fissi e non si usano come chiavi di spazio: uno spazio che aveva una di queste chiavi ha preso un numero in coda (`IMP` è diventato `IMP2`, le sue pagine `IMP2-1`, `IMP2-2`...), e la chiave `IMP-1` è dell'impatto, non più della pagina. Gli elementi nati prima con la chiave dello spazio sono stati rinumerati (per esempio `PRJ-7` è diventato `WP-2`): la chiave di prima resta valida e porta all'elemento con la chiave nuova, anche nei link, nelle query salvate e nei commit. I tipi creati dagli amministratori usano la chiave dello spazio.
- **Commit.** Una modifica al codice. Se il messaggio cita la chiave di una story (per esempio `WEB-2`), la story sa quale codice la realizza.
- **Rilascio.** Una versione di un servizio, con le story e i bug che contiene. Può essere solo pubblicata (esiste, ma non risulta installata) o già installata in uno o più ambienti: lo dicono i deploy.
- **Change.** La modifica alla produzione autorizzata, con il suo numero (per esempio in ServiceNow). Raccoglie i rilasci che la realizzano.
- **Gate.** Un controllo che dice se si può andare avanti: il cancello di una fase del progetto o il gate prima della produzione.
- **Certificazione.** Il documento con le prove di un change: cosa è stato rilasciato, i test, i controlli di sicurezza e il gate. Si firma con un'impronta e resta nello storico.
- **Ciclo di test.** Un giro di prove su un'applicazione, una versione e un ambiente: chi esegue quali casi e con che esito.
- **Da fare.** La pagina con tutto ciò che aspetta una persona: decisioni, valutazioni, impatti del suo team, lavoro di oggi.

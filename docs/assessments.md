# Valutazioni: sulla richiesta o sul progetto

Una valutazione è il parere di un team competente, sicurezza, architettura, privacy o compliance, dato con un questionario. Regia la può aprire in due momenti, a seconda di come lavora l'organizzazione:
- **sulla richiesta**, prima dell'approvazione: è il modello classico, quello di partenza;
- **sul progetto**, dopo l'approvazione: sul progetto nell'insieme e su ogni work package, cioè su ogni applicazione toccata o costruita. È il modello **«Demand snello, valutazioni nel progetto»**.

La valutazione funziona allo stesso modo nei due casi: questionario, team valutatore, scadenza, esito, chi decide, prescrizioni e requisiti che ne derivano.

## Il modello «Demand snello, valutazioni nel progetto»

Serve a chi nel demand decide solo cosa fare e se c'è budget, e rimanda le valutazioni tecniche al progetto.

**Nella richiesta.**
- La fase «Valutazione» diventa **«Stima di massima»**: tempi, costi (stima minima e massima) e applicazioni toccate, a grandi linee.
- Nessuna valutazione obbligatoria prima dell'approvazione.
- Per passare alla prioritizzazione basta la stima di costo: gli impatti non devono essere stimati uno per uno.

**Nel progetto.**
- Quando un work package passa a «Proposto», cioè il team viene coinvolto, si aprono le sue valutazioni:
  - **design review dell'applicazione**, sempre;
  - **security review dell'applicazione**, se l'applicazione ha criticità alta o critica;
  - **DPIA dell'applicazione**, se tratta dati personali o particolari;
  - **parere compliance e DORA del progetto**, se l'applicazione sostiene una funzione critica. Il parere è uno per progetto, non è obbligatorio.
- Un work package non passa «In corso» finché le sue valutazioni obbligatorie sono aperte o una ha esito non favorevole.
- Il progetto non passa «In esecuzione» finché sono aperte le valutazioni obbligatorie del progetto o di uno qualunque dei suoi work package.
- Le regole di apertura del work package vedono anche i **dati del suo progetto**, con il prefisso «progetto.»: per esempio «Progetto · Metodologia» (`progetto.metodologia`) o «Progetto · Dimensione» (`progetto.dimensione`), i campi che il tuo progetto ha. Così una regola può dire «apri la design review solo se il progetto non è correttivo» (`-project.metodologia: correttivo`) e una manutenzione correttiva non apre le stesse valutazioni di un progetto grande. L'editor del processo li propone tra i dati del work package; «progetto» da solo resta il titolo del progetto.

Le valutazioni si vedono nella scheda **Valutazioni** del progetto, con quelle di tutti i work package, e in quella di ogni work package. Da lì si apre anche una valutazione a mano.

## Come passarci

**Organizzazione nuova.** In **Configurazione → Inizia da qui** scegli «Richieste e progetti, in modo semplice» o «con controlli»: tutte e due portano le valutazioni sul progetto. Guarda l'anteprima e conferma.

**Organizzazione che lavora già.** Si aggiunge da «Inizia da qui» → **Che cosa ha portato** → **Aggiungi un altro punto di partenza**, oppure l'amministratore dell'istanza lo fa da riga di comando: [Applicare un modello a un'organizzazione esistente](operations.md#applicare-un-modello-a-unorganizzazione-esistente).

In tutti e due i casi:
- non si cancella niente: nascono i tipi di valutazione sul progetto e una **nuova versione** dei processi della richiesta, del progetto e del work package;
- le richieste e i work package già avviati restano sul loro percorso, con le valutazioni che avevano;
- le richieste nuove partono dalla versione nuova.

**Tornare indietro.** In «Inizia da qui» → **Che cosa ha portato** i tre processi risultano modificati: «Ripristina» li riporta alla versione di partenza.

## Regole e cancelli su misura

Il modo più semplice è la scheda **Valutazioni** della richiesta o del progetto, in **Configurazione → Come funzionano gli elementi**: si sceglie per quali elementi si apre ognuna, quando ed entro quanto, senza scrivere regole. Leggi [Come funzionano gli elementi](elements.md#le-valutazioni).

Per i casi particolari le regole che aprono le valutazioni sono regole dei processi come le altre:
- in **Configurazione → Processi**, processo del work package o del progetto, scheda Regole: «Quando entra in … allora apri la valutazione …»;
- per un tipo con ambito work package si aggiunge «solo per i work package con …», una condizione sui dati del work package (per esempio criticità dell'applicazione o classificazione dei dati).

Ogni tipo di valutazione ha un **ambito**, in Configurazione → Valutazioni → Tipi:
- **intera richiesta** oppure **ogni applicazione (impatto)**, aperti dal processo delle richieste;
- **intero progetto** oppure **ogni work package (applicazione)**, aperti dai processi del progetto e del work package.

Regia rifiuta una regola che apre un tipo dal processo sbagliato. La scheda del tipo dice **quando si apre**, con le regole che lo aprono.

Un cancello di un passaggio può chiedere le valutazioni chiuse con queste condizioni:
- sul work package: `open_mandatory_assessments`, `unfavorable_assessments`;
- sul progetto, per il progetto nell'insieme: `open_mandatory_project_assessments`, `unfavorable_project_assessments`;
- sul progetto, per tutti i work package: `open_mandatory_work_package_assessments`, `unfavorable_work_package_assessments`;
- sul progetto, tutte insieme: `open_mandatory_assessments`, `unfavorable_assessments`.

## Requisiti dalle prescrizioni

Quando una valutazione sul progetto si chiude con prescrizioni, queste diventano requisiti della richiesta da cui il progetto è nato, e dell'impatto da cui nasce il work package. Un progetto nato da zero, senza richiesta, tiene le prescrizioni sulla valutazione.

## L'esito diventa un dato dell'elemento

Prima qualcuno doveva copiare a mano l'esito di una valutazione (per esempio «Dimensione: piccolo, medio o grande») in un campo del progetto, e nessuna regola poteva reagire alla conclusione. Ora il tipo di valutazione sa cosa scrivere.

**Cosa scrive sull'elemento.** In Configurazione, Valutazioni, Tipi, nella sezione «Cosa scrive sull'elemento» si aggiungono righe del tipo «Quando la valutazione si conclude, scrivi nel campo Dimensione l'esito: se l'esito è Grande, scrivi Grande». Il valore può essere:
- l'esito: per ogni esito si sceglie l'opzione del campo (o «non scrivere niente»); su un campo di testo si scrive il nome dell'esito;
- il punteggio o la percentuale: su un campo numerico si scrive il numero; su un campo a scelta si indicano le fasce («da 0 in su: Piccolo, da 40: Medio, da 75: Grande»);
- la risposta a una domanda del questionario: su un campo a scelta si traduce ogni risposta in un'opzione.

Il campo può essere della richiesta o del progetto, oppure dell'impatto o del work package che la valutazione esamina. Il server controlla che il campo esista sul tipo giusto e che le opzioni siano valide. La scrittura avviene alla conclusione, dopo il passaggio di fase della valutazione: vale come ogni altra modifica (campi calcolati ricalcolati, regole «quando cambia il campo» che scattano) e nella storia e nell'audit si legge che viene dalla valutazione, per esempio «valutazione VAL-12».

**Regole che reagiscono.** L'evento «si conclude la valutazione» (`review:<tipo>`) fa scattare le regole del processo della richiesta o del progetto, con il campo già scritto: così la valutazione della Design Authority si apre solo se il progetto è grande. Vedi [Automazioni](automations.md).

**Forzare l'esito proposto.** Se il questionario ha un punteggio con delle soglie, propone un esito. Il team può sceglierne un altro, ma deve scrivere la motivazione (altrimenti il server risponde con `validation.reviews.outcome_override_reason`). L'audit della decisione registra l'esito proposto e se è stato forzato.

**Favorevole o favorevole con prescrizioni.** Chi sceglie «Favorevole» lo ottiene, purché non ci siano prescrizioni accettate: nessuna prescrizione si accetta da sola. Una prescrizione aggiunta a mano dal team nasce già accettata (è il team a scriverla); se poi si vuole l'esito semplice basta toglierla o scartare le altre, altrimenti il sistema chiede di scegliere un esito con prescrizioni invece di cambiarlo in silenzio.

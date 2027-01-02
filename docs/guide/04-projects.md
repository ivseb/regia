# Progetti: dal piano ai work package

*Capitolo 4 · Video 2:12 · per project manager, PMO e chi deve capire come un progetto arriva ai team*

[![Guarda il video: Progetti: dal piano ai work package (2:12)](video/04-projects.it.jpg)](video/04-projects.it.mp4)

## In questo capitolo

- Come una richiesta approvata diventa un progetto e dove lo trovi.
- Come leggere la panoramica, il semaforo e il piano con le milestone.
- Come dividere il lavoro in work package, uno per team o fornitore, e passarli ai team.
- Come si arriva dal work package all'epic e alle story sulla board del team, e da lì all'avanzamento.

## Prima di cominciare

- Parti dalla [decisione sulla richiesta](02-requests.md) e controlla il [budget dell'area](03-portfolio-budget.md). La creazione del progetto può essere automatica o manuale.
- Nell'esempio chi agisce è Davide Costa, project manager (ruolo «pmo»), e Paolo Riva, responsabile del team dell'app mobile.
- Nella demo due modifiche generano due work package. Prima di aggiungerne uno a mano controlla team e tipo di modifica in [Analisi](02-requests.md). Le sole verifiche e le aree da valutare restano nella richiesta. Se la stima sul work package è diversa, rivedi date e costi con il team.
- Ogni applicazione ha un team di riferimento: è quello che troverai come proprietario del work package.
- Il project manager deve essere indicato sul progetto (nell'esempio Davide Costa), altrimenti il semaforo avvisa che manca un ruolo obbligatorio.
- Il team che riceve il lavoro deve avere un responsabile (nell'esempio Paolo Riva) e dei membri.

## Il caso

Demo S.p.A. vuole i **bonifici istantanei nell'app mobile**. La richiesta, valutata in 40.000–45.000 €, ha due impatti: l'app mobile clienti (40 giorni di lavoro) e il modulo pagamenti (30 giorni). Lo sponsor, Marta Ferri, l'ha approvata.

Appena approvata, Regia ha creato il progetto «Bonifici istantanei nell'app mobile» (con un codice PRJ-…). Il project manager è Davide Costa, il referente business Luca Neri. La banca vuole la nuova versione dell'app, la 3.2.0, in una data fissa, e un collaudo prima del rilascio.

Davide deve trasformare la decisione in un piano: fasi, milestone, un work package per chi farà il lavoro (il team dell'app mobile, il team dei pagamenti, un fornitore per il test di sicurezza) e poi seguire il semaforo. Il team dei pagamenti ha già cominciato: due story su tre sono chiuse.

## Che cosa si vede nel video, passo per passo

### Il progetto nato dalla richiesta

1. **L'elenco dei progetti**
   - *Chi e dove:* Davide Costa apre **Progetti**.
   - *Che cosa vede:* una riga per progetto, con semaforo, avanzamento e prossima milestone.
   - *Perché:* è la vista di chi coordina più progetti: a colpo d'occhio sa dove guardare.
   - *Dopo:* il progetto nuovo è in elenco, senza che nessuno l'abbia creato a mano.
2. **Aprire il progetto**
   - *Che cosa fa:* apre «Bonifici istantanei nell'app mobile».
   - *Dopo:* si apre la pagina del progetto, con la fase «In pianificazione» e il pulsante **Avvia l'esecuzione**.
3. **La panoramica**
   - *Dove:* scheda **Panoramica**.
   - *Che cosa vede:* il semaforo («Progetto verde»), l'avanzamento, la prossima milestone, il budget e le date.
   - *Perché:* risponde alla domanda «come sta il progetto?» senza aprire altro. Il semaforo diventa giallo, per esempio, se manca un ruolo obbligatorio.
   - *Dopo:* sotto il semaforo compare ciò che richiede attenzione, per esempio «Nessuna scadenza: il margine non si può calcolare» finché non si imposta la scadenza del progetto.
   - *Nota:* a destra, «Persone e ruoli» mostra chi ha quale ruolo (referente business, project manager, sponsor, PMO).

### Il piano e le milestone

4. **La scheda Piano**
   - *Dove:* scheda **Piano**.
   - *Che cosa vede:* le fasi (Analisi, Realizzazione, Collaudo, Rilascio) e i work package su una linea del tempo, con le barre trascinabili.
   - *Perché:* è qui che il PM aggiusta le date; i work package che dipendono da altri si spostano insieme.
5. **La milestone del rilascio**
   - *Che cosa fa:* sotto la fase «Rilascio» preme **Aggiungi milestone**, scrive «Rilascio App mobile 3.2.0», sceglie come data il 31/03/2027 e preme **Aggiungi**.
   - *Perché:* la banca vuole una data fissa: una milestone è un punto che non scorre. Era già presente la milestone «Collaudo» (15/03/2027).
   - *Dopo:* la milestone compare nel piano e tra i collegamenti del progetto.

### I work package

6. **L'elenco dei work package**
   - *Dove:* scheda **Work package**.
   - *Che cosa vede:* un work package per il team dell'app mobile («App mobile: bonifico istantaneo») e uno per il team dei pagamenti («Motore dei pagamenti: bonifici istantanei»), nati dagli impatti della richiesta, ognuno con responsabile, modo di consegna e date.
   - *Perché:* un work package è la parte di lavoro che un team (o un fornitore) prende in carico.
7. **Un work package per il fornitore**
   - *Che cosa fa:* sotto «Aggiungi un work package» scrive «Penetration test del fornitore esterno», sceglie il modo di consegna **Fornitore** e preme **Aggiungi**.
   - *Perché:* il test di sicurezza lo fa un'azienda esterna: con il modo «Fornitore» se ne segue l'avanzamento dichiarato, non le story.
   - *Dopo:* il work package entra nell'elenco, senza fase, e il suo prossimo passo diventa la scelta del fornitore.
8. **Il prossimo passo**
   - *Che cosa fa:* nella riga del work package dell'app mobile segue il collegamento «Coinvolgi il team».
   - *Perché:* sotto ogni titolo, «Prossimo passo» dice che cosa manca e porta dove si fa.
9. **Coinvolgere il team**
   - *Che cosa fa:* preme **Coinvolgi il team**.
   - *Dopo:* il work package passa a «Proposto»: ora tocca al team, che può accettarlo o rimandarlo indietro.

### Dal work package alla board

10. **Il team accetta**
    - *Chi e dove:* Paolo Riva, responsabile del team dell'app mobile, apre il work package e preme **Accetta il work package**.
    - *Perché:* il team deve impegnarsi: nessuno può «consegnare» lavoro a un team senza che lo accetti.
    - *Dopo:* il work package diventa «Accettato» e sulla board del team nasce l'epic «Bonifici istantanei».
11. **Il prossimo passo diventa la board**
    - *Chi e dove:* di nuovo Davide, scheda **Work package**.
    - *Che cosa vede:* il prossimo passo ora è «Lavoro sulla board», con il collegamento all'epic.
12. **La prima story**
    - *Che cosa fa:* apre l'epic, scrive «Schermata di conferma del bonifico» nel campo «Aggiungi story» e preme **Aggiungi story**.
    - *Perché:* il PM può far partire il lavoro, ma da qui il dettaglio è del team (capitolo 5).

### L'esecuzione e l'avanzamento

13. **Avviare l'esecuzione**
    - *Che cosa fa:* torna sul progetto, preme **Avvia l'esecuzione** e conferma.
    - *Perché:* con un work package accettato il lavoro può cominciare; il passaggio di fase dice a tutti che da ora si spendono i soldi.
    - *Dopo:* il progetto passa a «In esecuzione».
14. **L'avanzamento**
    - *Dove:* panoramica del progetto.
    - *Che cosa vede:* l'avanzamento nasce dalle story che i team chiudono (nell'esempio due su tre del team dei pagamenti) e il semaforo dice come sta andando.

### Il lavoro rispetto al piano e ai soldi

- Chi: chi guida il progetto o la Finanza. Dove: il progetto → **Panoramica** → **Budget e costi**.
- **Il costo del piano accanto ai soldi.** Quando il piano ha dei costi e c'è un budget approvato, nella panoramica e tra i soldi del progetto si legge «Il piano costa 95.000 €, ne hai 90.000», in qualunque fase. Il costo è la somma delle stime delle parti; se qualcuna manca la riga lo dice, perché il costo vero può essere più alto. Se il piano costa più dei soldi il semaforo diventa almeno giallo. La riga la vede solo chi può vedere gli importi.
- **Prima di partire** la conferma avvisa se il piano costa più del budget, se mancano delle stime o se il piano è vuoto. Non ferma: se vuoi un blocco, aggiungi un controllo al processo.
- Con un budget approvato compare **Segui l'andamento**. Da lì Regia dice ogni mese quanto lavoro è fatto rispetto al piano, se è costato più o meno di quanto vale nel budget e quanto costerà alla fine di questo passo.
- Con **Cambia** si sceglie come si misura il lavoro fatto: dalle attività del piano, oppure con una percentuale scritta a mano.
- In **Grafico e mesi** ci sono i valori di ogni mese e gli indici dell'earned value (CPI e SPI), per chi li usa.

### La configurazione

15. **Verifica le regole del progetto.** In **Configurazione → Progetto** leggi il modello di partenza, le fasi con cancello, i documenti e le firme. **Modifica** accanto a **Chi approva** porta alla regola, se sei autorizzato.

### Prima di chiudere una fase protetta

Nel **Piano** apri i dettagli delle firme della fase. Verifica documenti, condizioni e nominativi disponibili. La dicitura **Ne basta uno** permette la firma di una delle alternative. Con la firma congiunta occorrono tutti. La freccia separa passi successivi. Se resta una sola persona disponibile, concorda una copertura con chi gestisce la regola o usa una [delega a tempo](../approvals.md).

Per separare realizzazione e verifica, prevedi un secondo passo con **Verifica indipendente**. Le assegnazioni e le ore registrate sulla fase possono escludere un candidato, anche quando firma per delega. La semplice appartenenza al team non basta a escluderlo. **Admin mantiene piena operatività** e può decidere d’ufficio con motivazione e traccia nel registro. [Come organizzare le firme](11-administration.md).

Se gestisci la regola, **Aggiungi una regola per fase** copia i firmatari del caso generale. Metti le eccezioni prima della regola senza condizioni. Nell’anteprima controlla quale riga si applica per prima.

**Deployment.** Se la tua organizzazione riusa l’autorizzazione del change, può bastare la conferma operativa. Verifica che ci siano una sola richiesta, un unico change autorizzato senza condizioni aperte e un solo [rilascio pianificato](06-releases-security.md) in produzione con data valida o finestra aperta. Se i riferimenti sono ambigui si segue il percorso ordinario. Completa comunque il cancello di fase.

![Configurazione del progetto con fasi, cancelli e regola di approvazione](img/04-projects.it.jpg)

## Si può configurare

Il processo del video è **quello di questo esempio**. In Regia lo decide l'organizzazione. Ciò che è davvero configurabile, per questo argomento:

- **Le impostazioni dei progetti** in **Configurazione → Progetti**: il modello predefinito, il metodo di avanzamento (per esempio pesato sulle stime), se una richiesta approvata diventa subito un progetto o se lo si crea a mano, se usare i programmi.
- **I ruoli del progetto**: quali ruoli compaiono (referente business, project manager, sponsor, PMO…), quali sono obbligatori e quali si ereditano dalla richiesta. Un ruolo obbligatorio mancante rende giallo il semaforo.
- **Le tolleranze della baseline**: di quanti giorni lavorativi può slittare una milestone o la fine, e di quale percentuale il budget, prima che scatti una change request.
- **Le fasi del progetto e i loro passaggi**: nel processo «Ciclo di vita del progetto», sotto **Configurazione → Tipi**.
- **Chi approva e sopra quale soglia**: in **Configurazione → Chi approva** (vedi [Approvazioni](../approvals.md)).
- **Le automazioni**, per esempio i promemoria: in **Configurazione → Automazioni**.

## Buono a sapersi

- Se «La richiesta approvata diventa un progetto» è disattivato, il progetto si crea a mano dalla richiesta approvata.
- Un work package «Fornitore» non ha story: se ne segue l'avanzamento che il fornitore dichiara.
- Un team deve accettare il work package prima che nasca l'epic sulla sua board. Se il referente del team non è chi dovrebbe, il work package non si può accettare: va impostato il «Referente del team» sul work package.
- Se una milestone cade fuori dalle date del progetto compare l'avviso «Cose che non tornano»: o si sposta la milestone o si allarga il progetto.
- Un progetto non si cancella: si annulla.
- Le date dei work package si cambiano dalla scheda Piano trascinando le barre; ciò che ne dipende si sposta insieme.
- Il semaforo non è un giudizio: si spiega, con l'elenco di ciò che richiede attenzione sotto di esso.
- Il PM non decide per il team: dopo l'accettazione, story e sprint sono del team.
- Il work package, una volta «Proposto», si accetta solo dal responsabile del team indicato sul work package stesso.
- Il progetto resta «In pianificazione» finché il PM non preme **Avvia l'esecuzione**: prima di quel momento il budget non si spende.

## La parte del progetto: lo strumento di chi la segue

Il progetto è lo strumento di chi lo coordina e del business: mostra l'insieme. Il work package è la **parte** affidata a un'area, ed è lo strumento di chi la segue.

- **Chi segue la parte.** Nella pagina del work package, «Chi segue questa parte» elenca i ruoli che la seguono e chi li ha. Di partenza sono il referente del team e il PM d'area, che il referente nomina da lì. Quali ruoli seguono una parte lo decide l'organizzazione: è la capacità «Può pianificare la sua parte del progetto» in Configurazione → Organizzazione → Chi può fare che cosa → Ruoli sugli oggetti.
- **Cosa fa chi segue la parte.** Aggiunge attività e milestone dentro la sua parte, ne cambia date e dipendenze, scrive la stima in giorni e la stima di costo. Non rinomina la parte, non la sposta di fase o di team, non la elimina e non tocca le altre parti: questo resta a chi coordina il progetto.
- **I conti della parte.** La stima di costo la scrive chi segue la parte; finché manca vale quella fatta sulla richiesta per quell'area. La quota di budget la assegna chi coordina, e la somma delle quote non supera il budget approvato. «Consumato» somma i costi e le ore registrati sul lavoro della parte; «Resta» è la quota meno consumato e impegnato.
- **Il costo pianificato del progetto** è la somma delle stime di costo delle parti.
- **Le milestone della parte** stanno nella pagina del work package e compaiono tra le milestone del progetto.
- **Il quadro delle parti.** Nella scheda dei work package del progetto, «Conti delle parti» mostra per ogni parte chi la segue, se è accettata, stima, quota e consumato, con i totali e le quote assegnate rispetto al budget approvato.
- **Il budget a tranche.** Con «Budget a tranche» acceso (Configurazione → Progetti; il modello «Dal demand al progetto» lo accende) il budget approvato di un progetto non è tutto disponibile dall'inizio: chi governa il budget lo sblocca un importo alla volta, quando lo decide, dal blocco «Budget sbloccato» della scheda dei work package. Chi coordina assegna le quote alle parti dentro ciò che è sbloccato: se una quota va oltre, Regia dice quanto è sbloccato e che serve chiedere un'altra tranche. Le quote già assegnate restano come sono; la somma delle tranche non supera mai il budget approvato. Se Finanza ha deciso dei periodi di sblocco, i soldi arrivano invece a rate: si leggono e si sbloccano in «Soldi del progetto», nella panoramica ([fondi per i progetti](../project-funds.md)).
- **Una parte nasce da pianificare.** Il work package nato da un'area toccata che è solo stimata nasce «Da pianificare»: l'area deve accettarlo. Nasce già avviato solo se sotto quell'area c'è già un'epic del team.
- **Accettare non è avviare.** L'area accetta la sua parte anche quando il cancello della fase precedente non è ancora approvato: il cancello ferma l'avvio del lavoro, non la presa in carico. Vale per la fase del work package che ha il significato «Accettata» (di partenza «Accettato»), che si dichiara nell'editor del processo.
- **Parti ferme a un cancello.** Quando il progetto è in esecuzione ma le parti non possono partire perché manca l'approvazione del cancello di una fase, la testata del progetto lo dice: quante parti sono ferme, a quale fase, quante sono già accettate, e il passo che le sblocca («Chiedi l'approvazione del cancello» per chi pianifica, «Apri il piano» per gli altri).
- **Un cancello può aprirsi da solo.** Se in «Chi approva» l'organizzazione ha scelto «Nessuna firma», il cancello non si chiede: nel piano si legge «Si apre da solo quando sono approvati» con i documenti che mancano, e si apre appena è approvato l'ultimo. Una fase senza documenti richiesti si apre quando il suo lavoro è concluso; se non ha nemmeno lavoro nel piano, chi pianifica preme **Controlla ora**. La storia del progetto dice che si è aperto da solo e perché, e il project manager riceve un avviso. Non c'è una deroga da chiedere, perché nessuno potrebbe firmarla: se un documento non serve si toglie dal piano documentale, e chi amministra può spegnere il cancello scrivendo il motivo.
- **La pagina della parte è il cruscotto di chi la segue.** Si apre su «La parte»: avanzamento, fine prevista e prossima milestone, consumato sulla quota, rischi aperti; poi chi la segue, lo stato dichiarato e i rischi della parte. «Piano» mostra la parte nel tempo (attività, milestone, oggi), le sue date, le milestone, le attività o l'epic, i deliverable e le dipendenze. «Conti» ha stima, quota, consumato e residuo, il consumato mese per mese e le ore registrate per persona. «Dati» tiene fase, modo di consegna, team, applicazione, fornitore e stima in giorni.
- **Le parti che segui.** In testa a Progetti, chi segue una o più parti le trova tutte insieme, su tutti i progetti aperti: stato, avanzamento, prossima milestone, quanto resta della quota, rischi aperti.
- **I rischi della parte.** Chi segue la parte collega i rischi della sua area alla parte; chi coordina li ritrova nella panoramica del progetto insieme a quelli del progetto.
- **I deliverable della parte.** Su una parte non affidata a un fornitore i deliverable li aggiunge e li consegna chi la segue; li accetta chi coordina il progetto. Con un fornitore restano con contratto e SAL, nei dati della parte.
- **Milestone interne e baseline.** Le milestone che chi segue la parte fissa dentro la sua parte non cambiano il perimetro del progetto: nate dopo la baseline non aprono una variazione. Una milestone contrattuale sì.
- **La variazione la chiede anche chi segue una parte.** Se alla parte servono più tempo o più budget di quanto approvato, chi la segue apre la richiesta di variazione dal piano del progetto (il piano della parte porta lì); la decide chi approva il progetto.
- **Se cambiano i soldi la firma è una sola.** Una change request che chiede un budget diverso da quello approvato si firma insieme alla nuova versione del budget che ne nasce: chi firma i soldi legge il motivo, la scadenza nuova e le parti aggiunte o tolte, e con la stessa firma cambiano budget, scadenza e baseline. Se dice di no non cambia niente. L'importo da scrivere è quello di tutto il progetto, su tutti gli anni. Se la nuova versione non può partire, la change request resta «Da inviare» e dice perché. Ritirando l'una si ritira anche l'altra. Senza un importo nuovo, o se il progetto non ha ancora un budget approvato, la decide chi approva il progetto.
- **Un budget già firmato non si rifirma.** Quando si approva una nuova versione del budget la baseline prende i soldi nuovi da sola, con lo stesso piano, e la storia lo dice. Una previsione o una spesa oltre la tolleranza aprono invece una change request, come prima.

## Il piano documentale del progetto

Un progetto non decide da solo quali documenti gli servono: lo dice il **piano documentale**, che chi amministra imposta in Configurazione, Piano documentale. Ogni riga è un documento (per esempio l'analisi dei requisiti) con la condizione per cui serve, scritta sui dati del progetto («dimensione del progetto: Media oppure Grande»), la fase entro cui deve essere pronto, chi lo scrive, chi lo rivede, chi lo approva e il modello di pagina da cui parte.

- **Nasce da solo.** Quando i dati del progetto rispettano la condizione, nella scheda Documenti compare il documento con la sua pagina, già collegata, scritta a partire dal modello. Nel testo del modello i segnaposto `{{progetto.titolo}}`, `{{progetto.chiave}}` e `{{progetto.<campo>}}` si riempiono con i dati del progetto al momento della creazione; quelli senza valore spariscono. Valgono anche i segnaposto della richiesta d'origine (la prima richiesta collegata al progetto; vuoti se non ce n'è): `{{richiesta.titolo}}`, `{{richiesta.chiave}}`, `{{richiesta.descrizione}}`, `{{richiesta.<campo>}}` e `{{richiesta.<dato>}}` (per esempio `{{richiesta.stima_max}}`).
- **Chi lo scrive e chi lo approva.** L'autore è un ruolo del progetto o un gruppo: la prima persona di quel ruolo riceve la pagina da scrivere. L'approvatore è **facoltativo** e può essere un ruolo e/o un gruppo. Con l'approvatore, la pagina è un documento controllato: rivede chi è indicato come revisore (se manca, gli stessi approvatori) e poi approva; il documento è pronto quando la versione è approvata. Senza approvatore, il documento resta richiesto, nasce con la sua pagina e il suo autore, e **è finito quando l'autore preme «Segna completo»** (serve almeno una versione salvata della pagina). Non c'è nessuna approvazione da aspettare.
- **Il cancello della fase.** I documenti richiesti non ancora pronti (approvati, o completi se senza approvatore) fanno mancare il cancello delle fasi a cui sono legati, e delle fasi precedenti. In Configurazione si sceglie se il cancello **blocca** o solo **avvisa** (nello storico resta una nota). Un documento senza fase non blocca nessun cancello; conta solo nel numero dei documenti mancanti.
- **Se i dati cambiano.** Se la condizione non è più vera, un documento non ancora approvato diventa «non più richiesto» con una nota; la pagina resta e nulla si cancella. Un documento già approvato resta richiesto. Se la condizione torna vera, il documento torna richiesto. Un documento annullato a mano non si riattiva da solo.
- **Fascicolo e stampa.** Dalla scheda Documenti si apre il **fascicolo del progetto**: l'elenco dei documenti con stato, versione che vale, chi ha approvato (o completato) e quando, e l'impronta del testo (sha256), poi i testi. «Stampa o PDF» usa la stampa del browser; ogni documento si stampa anche da solo.
- **Modelli di piano.** In Configurazione, Modelli di piano, l'organizzazione aggiunge ai quattro modelli di sistema i suoi (per esempio le fasi del suo ciclo di vita), con il cancello acceso fase per fase. Compaiono tra i modelli a disposizione dei progetti nuovi.
- **Il processo si sceglie da un campo.** Se un processo del tipo ha la condizione «si applica quando» su un campo, cambiare quel campo, anche dopo la creazione, sposta il progetto nel processo che corrisponde. Succede solo se il progetto non è concluso né annullato; la fase si porta per nome, altrimenti il progetto è ancora nella fase iniziale e passa alla iniziale del nuovo, altrimenti alla prima fase della stessa categoria. Se non c'è corrispondenza il progetto non si sposta: la scheda lo dice con un avviso e nello storico resta una riga. Le regole «alla creazione» del nuovo processo non si rieseguono.

## Per approfondire

- [Governo dei progetti](../projects-oversight.md): quali progetti guardare, chi aspetta chi e dove il processo non è stato seguito.
- [Come funziona Regia](../how-it-works.md): il percorso dalla richiesta alla produzione.
- [Progetti: piano, modi di consegna, panoramica, baseline](../development/projects.md)
- [Coinvolgere i team](../development/involve-team.md)
- [Approvazioni](../approvals.md)

## Il modello «Dal demand al progetto»

Da «Inizia da qui», scegliendo «Richieste e progetti» (semplice o con controlli; o con `regia tenant apply-model --slug … --model demand_project`) un'organizzazione può scegliere un percorso unico dalla richiesta al progetto. Si applica anche dopo gli altri modelli; le richieste e i progetti già avviati restano sul loro percorso. Si può riapplicare: chi lo ha applicato in una versione precedente riceve le correzioni, e le richieste e i progetti fermi nelle fasi corrette passano alla versione nuova.

- **La richiesta** va da «Bozza» a «Candidata», poi «In messa a punto» (chi la prende in carico la stima e prepara il budget), «Verifica del budget» (qui decidono lo sponsor e gli organi previsti dalle soglie) e «In portafoglio». Fuori percorso restano «Respinta», «Ritirata», «Rimandata» (all'anno dopo) e «Sospesa». Sulla richiesta stanno solo il bisogno, la stima e le aree toccate: le valutazioni tecniche si fanno sul progetto.
- **Il progetto nasce da solo** appena la richiesta entra «In portafoglio», e parte da «Disegno». Per passare alla pianificazione serve che sia nominato chi coordina; entrando in pianificazione si aprono le valutazioni dei work package.
- **Più progetti dalla stessa richiesta.** Se il lavoro si divide in più progetti, nella Sintesi della richiesta c'è **Crea un altro progetto**: basta un titolo e chi lo coordina. Il nuovo progetto parte senza work package e senza budget della richiesta, che restano sul primo: così non si contano due volte. La richiesta si chiude quando si chiude l'ultimo dei suoi progetti.
- **Chi nomina chi.** Il PMO di progetto lo nominano i membri degli organi di governo (per esempio il comitato investimenti). Il PM d'area lo nomina il responsabile del team sul work package. L'amministratore può sempre.
- **Il documento dei requisiti di business (BR)** nasce in bozza con il progetto, già compilato con obiettivi, requisiti, benefici e perimetro della richiesta; lo approva chi coordina. Stato e link stanno in cima a «La richiesta del business» nella Panoramica.
- **L'avvio contro il budget.** Il progetto va in esecuzione solo se il costo pianificato non supera il budget approvato della richiesta; altrimenti si riduce il perimetro o si chiede una nuova versione del budget. Quando il progetto parte, la richiesta lo segue; quando si chiude, si chiude anche lei. Per questo la richiesta «In portafoglio» non va in esecuzione a mano: il passaggio chiede che il progetto sia partito (il dato `started_projects`), e solo chi amministra può farlo d'ufficio. A tutti gli altri la richiesta dice che aspetta il progetto, con il collegamento «Apri il progetto».
- **L'avvio con le aree.** Il progetto va in esecuzione solo quando ogni area ha accettato la sua parte (per le condizioni: `parts_to_accept`). Finché ne manca una, il passaggio dice di coinvolgere i team che mancano. Un'organizzazione che non vuole questo controllo lo toglie dall'editor del processo.
- **La chiusura.** Anche la chiusura segue il progetto: quando si chiude l'ultimo progetto aperto la richiesta passa a «Chiusa» da sola. Finché un suo progetto è aperto la richiesta non si chiude a mano e dice che aspetta il progetto (per le condizioni: `open_projects`). Nella messa a punto il punteggio di portafoglio è facoltativo, e la richiesta non aspetta le stime dei team: le aree stimano la loro parte nel progetto.
- **Cosa resta sulla richiesta.** Il bisogno («Cosa si chiede»), i dati con stima e budget, le aree toccate (applicazioni e team), le approvazioni del budget, lo status report del progetto e gli allegati. Valutazioni dei team, requisiti, piano e gate di rilascio non compaiono sulla richiesta: i requisiti delle richieste d'origine stanno nella scheda «Requisiti» del progetto, il resto nel piano e sulle applicazioni. Un progetto nato senza richiesta ne ottiene una in portafoglio al momento dell'avvio.
- **Le aree toccate in ordine di priorità.** Nella scheda «Aree toccate» della richiesta, chi può modificare le aree le mette in ordine con i pulsanti «sposta su» e «sposta giù»: l'ordine si salva subito e ogni area mostra il suo posto; chi legge soltanto vede il numero. Un'area annullata non occupa un posto, una aggiunta dopo va in coda. In portafoglio l'ordine è fermo come le aree. Le parti del progetto nascono in quell'ordine e ne portano il numero: colonna «Priorità» nei conti delle parti e riga «Priorità per il business» nei dati della parte.
- **La stima di massima nel tempo.** Nella messa a punto, tra i dati della richiesta, si indica da quale a quale trimestre ci si aspetta il lavoro («Stima di massima nel tempo»): senza, la verifica del budget non si chiede. Il periodo compare in «Cosa si chiede» e nella sintesi, la roadmap lo mostra da subito e il progetto che nasce lo eredita come finestra di partenza; da lì il piano del progetto lo precisa. Per le condizioni del processo i dati sono `planned_start` e `planned_end`.
- **In portafoglio la richiesta si cambia solo nel budget.** Da quando la richiesta è in portafoglio, titolo, descrizione, campi, dati e aree toccate non si modificano più: quello che il business ha chiesto è deciso, e il perimetro lo cambia una change request del progetto. Restano il budget, con le sue versioni, i commenti, gli allegati e i ruoli. È una scelta dell'organizzazione («Configurazione → Demand»), che il modello accende se nessuno l'ha mai impostata; chi amministra modifica d'ufficio, con la traccia nella storia.
- **La dimensione del progetto.** Per passare dal disegno alla pianificazione chi coordina indica la dimensione del progetto (grande, media, piccola) nei campi del progetto. Un'organizzazione che non la usa stacca il controllo dal passaggio nell'editor del processo.
- **Il business recepisce stime e piano.** Tra la pianificazione e l'esecuzione c'è il passo «In attesa del business»: chi coordina ci porta il progetto quando stime e piano sono pronti, e l'avvio spetta a chi rappresenta il business sul progetto. Se quel ruolo non è assegnato, il passaggio lo dice e porta a «Persone e ruoli».

## Capitolo successivo

[Capitolo 5: Il lavoro dei team](05-team-work.md)

## Portare in Regia un progetto già approvato

In **Progetti → Nuovo progetto** scegli **Riprendi un progetto già approvato**. Riporta il titolo, il codice esterno dell’approvazione, la fase se nota e le decisioni. Verifica se il progetto esiste e apri il risultato proposto. Se non ci sono corrispondenze, conferma la creazione. La fase dichiarata documenta la partenza. Controlla sul piano le date, le fasi e le approvazioni effettive prima di avanzare. Il percorso funziona con il solo modulo Progetti.

## Riconciliare la stima con il lavoro

Con Demand attivo il responsabile del piano può aprire **Riconcilia impatti e lavoro** nella panoramica di un progetto con richieste e pacchetti. Controlla gli impatti esclusi o senza copertura. Associa il lavoro comune a più impatti. L’origine resta fissa, i collegamenti aggiuntivi si possono rimuovere. Le giornate del piano si contano per pacchetto, le ore e i consuntivi una volta sola per registrazione. Ad esempio, lo stesso intervento sul pagamento può servire sia il portale sia la contabilità. Collegarlo a entrambi lascia due ore registrate pari a due ore. La stima preliminare sulla richiesta resta separata.

Nei documenti collegati trovi la revisione al collegamento e quella presente alle decisioni registrate da quando è attiva la funzione. Apri il riferimento storico per leggere quella revisione. Quando la pagina oppure il contenuto collegato cambia, verifica di nuovo la prova. Per le decisioni precedenti senza registrazione non viene ricostruita una versione ipotetica.

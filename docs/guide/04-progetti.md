# Progetti: dal piano ai work package

*Capitolo 4 · 2 minuti · per project manager, PMO e chi deve capire come un progetto arriva ai team*

[![Guarda il video: Progetti: dal piano ai work package (2 min)](video/04-progetti.it.jpg)](video/04-progetti.it.mp4)

## In questo capitolo

- Come una richiesta approvata diventa un progetto e dove lo trovi.
- Come leggere la panoramica, il semaforo e il piano con le milestone.
- Come dividere il lavoro in work package, uno per team o fornitore, e passarli ai team.
- Come si arriva dal work package all'epic e alle story sulla board del team, e da lì all'avanzamento.

## Prima di cominciare

- Serve una richiesta approvata dallo sponsor (capitolo 3): se l'organizzazione l'ha configurato, il progetto nasce da sola.
- Nell'esempio chi agisce è Davide Costa, project manager (ruolo «pmo»), e Paolo Riva, responsabile del team dell'app mobile.
- La richiesta deve avere almeno un impatto su un'applicazione: dagli impatti nascono i work package.
- Ogni applicazione ha un team di riferimento: è quello che troverai come proprietario del work package.
- Il project manager deve essere indicato sul progetto (nell'esempio Davide Costa), altrimenti il semaforo avvisa che manca un ruolo obbligatorio.
- Il team che riceve il lavoro deve avere un responsabile (nell'esempio Paolo Riva) e dei membri.

## Il caso

Demo S.p.A. vuole i **bonifici istantanei nell'app mobile**. La richiesta, valutata in 2-3 milioni di euro, ha due impatti: l'app mobile clienti (40 giorni di lavoro) e il modulo pagamenti (30 giorni). Lo sponsor, Marta Ferri, l'ha approvata.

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
    - *Che cosa fa:* apre l'epic, scrive «Schermata di conferma del bonifico» nel campo «Aggiungi una story a questa epic» e preme **Aggiungi la story**.
    - *Perché:* il PM può far partire il lavoro, ma da qui il dettaglio è del team (capitolo 5).

### L'esecuzione e l'avanzamento

13. **Avviare l'esecuzione**
    - *Che cosa fa:* torna sul progetto, preme **Avvia l'esecuzione** e conferma.
    - *Perché:* con un work package accettato il lavoro può cominciare; il passaggio di fase dice a tutti che da ora si spendono i soldi.
    - *Dopo:* il progetto passa a «In esecuzione».
14. **L'avanzamento**
    - *Dove:* panoramica del progetto.
    - *Che cosa vede:* l'avanzamento nasce dalle story che i team chiudono (nell'esempio due su tre del team dei pagamenti) e il semaforo dice come sta andando.

### La configurazione

15. **Le regole dei progetti**
    - *Dove:* **Configurazione → Progetti**.
    - *Perché:* fasi, ruoli e regole dei progetti sono quelli di questa organizzazione, non fissi nel prodotto.

## Si può configurare

Il processo del video è **quello di questo esempio**. In Regia lo decide l'organizzazione. Ciò che è davvero configurabile, per questo argomento:

- **Le impostazioni dei progetti** in **Configurazione → Progetti**: il modello predefinito, il metodo di avanzamento (per esempio pesato sulle stime), se una richiesta approvata diventa subito un progetto o se lo si crea a mano, se usare i programmi.
- **I ruoli del progetto**: quali ruoli compaiono (referente business, project manager, sponsor, PMO…), quali sono obbligatori e quali si ereditano dalla richiesta. Un ruolo obbligatorio mancante rende giallo il semaforo.
- **Le tolleranze della baseline**: di quanti giorni lavorativi può slittare una milestone o la fine, e di quale percentuale il budget, prima che scatti una change request.
- **Le fasi del progetto e i loro passaggi**: nel processo «Ciclo di vita del progetto», sotto **Configurazione → Tipi**.
- **Chi approva e sopra quale soglia**: in **Configurazione → Chi approva** (vedi [Approvazioni](../approvazioni.md)).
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

## Per approfondire

- [Come funziona Regia](../come-funziona.md): il percorso dalla richiesta alla produzione.
- [Progetti: piano, modi di consegna, panoramica, baseline](../sviluppo/progetti.md)
- [Coinvolgere i team](../sviluppo/coinvolgi-team.md)
- [Approvazioni](../approvazioni.md)

## Capitolo successivo

[Capitolo 5: Il lavoro dei team](05-lavoro-dei-team.md)

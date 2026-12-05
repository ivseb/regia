# Test: casi, piani ed esecuzione

*Capitolo 7 · 10 minuti · per chi collauda e per chi coordina i test*

[![Guarda il video: Test, casi, piani ed esecuzione (2 min)](video/07-test.it.jpg)](video/07-test.it.mp4)

Demo S.p.A. è una banca. Il rilascio «App mobile 3.2.0» porta i bonifici istantanei nell'app per i clienti. Prima che esca, il team di test deve provare che funzionano, e anche che si fermano nel modo giusto quando un cliente supera il limite giornaliero. In questo capitolo segui quel collaudo, dal caso di test scritto al difetto aperto.

## In questo capitolo

- Scrivere un caso di test con i suoi passi.
- Pianificare un ciclo di collaudo per una versione.
- Eseguire un caso passo per passo e segnare l'esito.
- Aprire un difetto da un passo fallito.
- Ritrovare l'esito nella certificazione del rilascio.

## Prima di cominciare

- Il modulo **Gestione dei test** deve essere acceso (**Configurazione → Moduli**). Il menu mostra allora la voce **Test**.
- Per scrivere casi, cartelle e cicli serve il ruolo **Responsabile dei test**. Per eseguire i test serve il ruolo **Tester**. Senza questi ruoli puoi solo guardare, e la pagina te lo dice, con il nome di chi può concederli.
- Chi amministra l'organizzazione può fare tutto: nel video il collaudo è svolto con quell'accesso.
- Deve esistere lo spazio di lavoro dell'applicazione (qui «App mobile») e l'applicazione nel catalogo (qui «App mobile clienti»).

## Scrivere i casi

1. Apri **Test** dal menu. Si apre il **Piano dei test**. In alto scegli lo spazio di lavoro. A sinistra ci sono le cartelle, a destra i casi della cartella scelta.
   - Il piano non ha un pulsante «Nuovo piano»: il piano sono le cartelle. Una buona abitudine è una cartella per rilascio, come «Bonifici istantanei · App mobile 3.2.0».
   - Ogni caso mostra la chiave (per esempio TC-12), il numero di passi, quanti elementi verifica e l'ultimo esito.
2. Scegli la cartella del rilascio. Qui ci sono già due casi: «Bonifico istantaneo sotto il limite giornaliero» e «Bonifico oltre il limite: rifiuto con messaggio chiaro».
3. Manca lo scenario del beneficiario che non risponde. Premi **Nuovo caso**, scrivi il titolo («Beneficiario non raggiungibile») e premi **Crea e scrivi i passi**. La cartella scelta è già proposta.
4. Si apre la pagina del caso, nella scheda **Passi**. Scrivi le **Precondizioni** (cosa deve valere prima di cominciare). Poi, per ogni passo, l'**Azione** e il **Risultato atteso**. Il campo **Dati** serve per valori precisi, come un importo.
5. **Aggiungi un passo** per un secondo passo. Con **Salva i passi** nasce una versione nuova. Le versioni vecchie restano e un'esecuzione ricorda quale ha usato.

## Pianificare il ciclo

1. In **Test** apri la scheda **Cicli**. Un ciclo raccoglie i casi da provare su una versione di un'applicazione, in un ambiente (qui «collaudo»).
2. Per cercare un ciclo scrivi nel campo di ricerca il nome, la versione o il numero di change, e premi **Cerca**.
3. Se il ciclo non c'è, crealo con **Nuovo ciclo**: nome, applicazione, versione, ambiente e **Numero di change**. Quel numero lega il ciclo alla certificazione del rilascio.
4. Apri il ciclo e premi **Pianifica casi**. Scegli lo spazio e **Tutti i casi di una cartella**, poi **Aggiungi al ciclo**. Regia aggiunge anche le sottocartelle e salta i casi già presenti.
5. Nella pagina del ciclo vedi la percentuale eseguita, i numeri per esito e i **Casi pianificati**, ognuno con il suo ultimo esito.

## Eseguire un caso

1. Nei **Casi pianificati** premi **Esegui** sul caso da provare. L'esecuzione copia i passi della versione attuale del caso.
2. Per ogni passo premi uno tra **Superato**, **Fallito**, **Bloccato** e **N/A**. Se il passo fallisce o è bloccato compare il campo **Risultato effettivo**: scrivi che cosa è successo davvero. Nel collaudo dei bonifici l'app, oltre il limite, mostra «Errore tecnico 500» invece del messaggio atteso.
3. Sotto il passo fallito premi **Crea il bug da questo passo**. La descrizione si scrive da sola: caso, ciclo, versione, ambiente, change, passo, dati, risultato atteso ed effettivo. Controlla titolo e priorità e premi **Crea il bug**.
4. Registra gli altri passi e premi **Concludi**. L'esito si calcola dai passi: basta un passo fallito per far fallire il caso.
5. Se hai sbagliato, **Annulla l'esecuzione** la cancella, purché non abbia aperto bug.

## Chi fa che cosa, in breve

- Il **Responsabile dei test** scrive casi e cartelle, crea i cicli e pianifica i casi.
- Il **Tester** esegue i casi e segna l'esito di ogni passo.
- Chi sviluppa riceve il **bug** aperto dal passo fallito, con tutti i dati per riprodurlo.
- Chi approva la change legge l'esito nella **certificazione del rilascio**.
- Le stesse persone possono avere più ruoli: nei team piccoli chi scrive il caso lo esegue anche.

## Ritrovare l'esito

1. Torna al ciclo. I casi mostrano il loro esito, il caso fallito indica il bug aperto, e in fondo trovi i **Difetti trovati**.
2. Nella pagina del ciclo il **Numero di change** è un link. Aprilo: è la **Certificazione del rilascio**, dove i test del ciclo e i difetti aperti compaiono accanto al rilascio e al resto dei controlli.
3. La certificazione dice con chiarezza quando ci sono segnalazioni, per esempio un test fallito o un difetto grave aperto, così chi approva la change le legge prima di decidere.

## Se qualcosa non torna

- **Non vedi la voce Test.** Il modulo non è acceso: chi amministra lo accende in **Configurazione → Moduli**.
- **I pulsanti Nuovo caso o Esegui mancano.** Non hai il ruolo giusto. La pagina scrive quale serve e chi può concederlo.
- **Il ciclo non si trova.** Cerca per numero di change: è l'identificativo più preciso, e due cicli possono avere lo stesso nome.
- **Il caso non compare nel ciclo.** Controlla che sia nella cartella scelta e che non sia obsoleto: i casi obsoleti si saltano.
- **Il passo non salva l'esito.** Il campo **Risultato effettivo** si salva quando esci dal campo: poi premi di nuovo il pulsante dell'esito se serve.
- **Hai scritto i passi mentre un collega li cambiava.** Regia non sovrascrive: ti avvisa che i passi sono cambiati.

## Buono a sapersi

- **Chi può fare cosa.** Scrivere casi e cicli è del Responsabile dei test, eseguire è del Tester. Chi non ha il ruolo vede lo stato e chi può concederlo.
- **Un caso fallito non si «aggiusta» a mano.** Dopo la correzione si esegue di nuovo il caso: il nuovo esito va sul caso pianificato ed è quello che contano la certificazione e il gate.
- **Un caso con esecuzioni** non si toglie dal ciclo: si segna come non applicabile.
- **Chiudi il ciclo** quando il collaudo è finito: impedisce nuove esecuzioni. Si può riaprire.
- **I risultati automatici** della pipeline (formato JUnit) entrano nello stesso ciclo e contano come gli altri.
- **Lo strumento dei test** si sceglie in **Configurazione → Gestione dei test**: Regia, ALM o entrambi.
- Il titolo del bug creato dal passo ha oggi un pezzo in italiano anche nell'interfaccia inglese.

## Per approfondire

- [Gestione dei test](../test-management.md): piano, casi, cicli, regressione per rischio e casi proposti dall'AI.
- [API dei test automatici](../api-test.md): come la pipeline manda i risultati JUnit.
- [ALM/Quality Center](../devsecops-alm.md): se i test restano in ALM.
- [Rilasci e certificazione](../rilasci.md): dove l'esito del ciclo arriva alla change.

## Capitolo successivo

[Capitolo 8: Rischi, incidenti e conformità](08-rischi-conformita.md)

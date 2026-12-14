# Test: casi, piani ed esecuzione

*Capitolo 7 · Video 2:10 · per chi collauda e per chi coordina i test*

[![Guarda il video: Test, casi, piani ed esecuzione (2:10)](video/07-test.it.jpg)](video/07-test.it.mp4)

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

## Il caso

Demo S.p.A. sta per rilasciare l'«App mobile 3.2.0», che porta i bonifici istantanei ai clienti. Il collaudo è fissato in ambiente «collaudo», sotto il numero di change con cui la banca autorizza il rilascio. Se i bonifici non funzionano, o non si fermano come devono, a rischiare sono i soldi dei clienti e la reputazione della banca.

Nella cartella «Bonifici istantanei · App mobile 3.2.0» due casi sono già scritti: «Bonifico istantaneo sotto il limite giornaliero» (importo di prova 1.200,00 euro) e «Bonifico oltre il limite: rifiuto con messaggio chiaro» (60.000,00 euro, con un limite giornaliero di 50.000). Un collega ha già eseguito il primo e l'ha superato. Il secondo va ancora provato. Manca lo scenario della banca del beneficiario che non risponde.

Nel capitolo il team di test scrive il terzo caso, apre il ciclo «Collaudo dei bonifici istantanei» (versione 3.2.0), esegue il caso del limite e scopre che l'app mostra «Errore tecnico 500» invece del messaggio atteso. Apre il difetto, e l'esito compare nella certificazione del rilascio.

## Che cosa si vede nel video, passo per passo

Nel video agisce una sola persona, con l'accesso di amministrazione, che vale sia come Responsabile dei test sia come Tester. In un'organizzazione vera le due parti sono di persone diverse.

### Scrivere i casi

1. **Apri «Test» dal menu.** Si apre il **Piano dei test** con lo spazio «App mobile» scelto in alto. Il piano non ha un pulsante «Nuovo piano»: il piano sono le **cartelle** a sinistra, e il team ne tiene una per ogni rilascio. *Perché:* chi guarda trova subito che cosa va provato per quella versione.
2. **Scegli la cartella «Bonifici istantanei · App mobile 3.2.0».** A destra stanno i due casi già scritti, ognuno con chiave (per esempio TC-12), numero di passi, quanti elementi verifica e ultimo esito. *Perché:* prima di scrivere si guarda che cosa c'è, per non fare doppioni.
3. **Premi «Nuovo caso» e scrivi il titolo «Beneficiario non raggiungibile».** La cartella corrente è già proposta. *Perché:* il caso è uno scenario che si può rifare identico a ogni rilascio.
4. **Premi «Crea e scrivi i passi».** Il caso nasce in «Bozza» e si apre sulla scheda **Passi**.
5. **Scrivi precondizione, azione e risultato atteso.** Precondizione: «La banca del beneficiario è spenta nell'ambiente di prova». Azione: «Invia un bonifico istantaneo a quella banca». Risultato atteso: «L'app dice che il beneficiario non è raggiungibile». Il campo **Dati**, qui non usato, serve per valori precisi come un importo. *Perché:* chi esegue deve sapere da dove parte e che cosa deve vedere, senza interpretare.
6. **Premi «Aggiungi un passo» e «Salva i passi».** Secondo passo: «Controlla il saldo», con atteso «Nessun importo è uscito dal conto». Il salvataggio crea una versione nuova. *Perché:* le versioni vecchie restano e ogni esecuzione ricorda quale ha usato, così un esito non cambia significato se il caso viene riscritto. Se un collega salva mentre scrivi, Regia te lo dice invece di sovrascrivere.

### Pianificare il ciclo

7. **Apri il [rilascio](06-rilasci-sicurezza.md) e scegli «Verifica UAT · 3.2.0».** Il collegamento apre i cicli di accettazione filtrati per il componente. Se parti da **Test → Cicli**, controlla gli stessi filtri.
8. **Apri il ciclo.** Verifica applicazione, versione, ambiente e numero di change. Una firma sulla 3.1.0 non copre la 3.2.0 dello stesso change. Per una versione diversa crea un ciclo e riusa il piano.
9. **Premi «Pianifica casi».** Scegli lo spazio «App mobile», **Tutti i casi di una cartella**, la cartella del rilascio e **Aggiungi al ciclo**. Regia aggiunge anche le sottocartelle e salta i casi obsoleti e quelli già presenti: il caso del collega resta com'è, con il suo esito. Ora i **Casi pianificati** sono tre.

### Eseguire il caso e aprire il difetto

**Controlla le revisioni prima di eseguire.** Espandi **Stato attuale dei casi**. Se il caso è in bozza o è cambiato, confronta i passi con il comportamento atteso per questa versione. Chiedi la revisione prevista dal team. Ogni esecuzione conserva i passi usati, anche dopo una modifica del caso.

![Revisioni dei casi pianificati per il collaudo](img/07-test.it.jpg)

10. **Premi «Esegui» sul caso oltre il limite.** L'esecuzione copia i passi della versione attuale e li presenta uno alla volta.
11. **Segna il primo passo «Superato».** Il modulo del bonifico si apre come previsto. Per ogni passo gli esiti sono **Superato**, **Fallito**, **Bloccato** e **N/A**.
12. **Segna il secondo passo «Fallito».** Con 60.000,00 euro l'app non mostra «Superato il limite giornaliero di 50.000 euro» ma un errore generico. Nel campo **Risultato effettivo** scrivi «L'app dice «Errore tecnico 500»». *Perché:* il campo compare solo per un passo fallito o bloccato e dice a chi sviluppa che cosa è successo davvero, a confronto con l'atteso.
13. **Premi «Crea il bug da questo passo», controlla e premi «Crea il bug».** Regia compone la descrizione: caso, ciclo, versione, ambiente, change, passo, dati, risultato atteso ed effettivo. *Che cosa cambia:* nasce un bug collegato al caso che l'ha trovato, al ciclo e al change, e arriva a chi sviluppa con tutto il necessario per riprodurlo.
14. **Segna il terzo passo «Superato» e premi «Concludi».** Nessun importo è uscito dal conto. L'esito si calcola dai passi: basta un passo fallito per far fallire il caso, quindi qui il caso è «fallito». L'esito va sul caso pianificato.

### Ritrovare l'esito

15. **Torna al ciclo.** Un caso è superato, uno fallito (con il bug aperto), uno è ancora da eseguire: il nuovo «Beneficiario non raggiungibile». In fondo **Difetti trovati** elenca il bug.
16. **Apri il numero di change.** Nel ciclo è un link e porta alla **Certificazione del rilascio**.
17. **Leggi la certificazione.** Raccoglie gli esiti del ciclo e il difetto aperto, accanto al rilascio e agli altri controlli, ed è pronta da incollare nella change. *Perché:* chi approva legge le segnalazioni, come un test fallito o un difetto grave aperto, prima di decidere.
18. **Ultima didascalia del video:** ruoli, tipi di caso e regole del gate sono di questa organizzazione e si cambiano in Configurazione. Vedi la sezione che segue.

## Chi fa che cosa, in breve

- Il **Responsabile dei test** scrive casi e cartelle, crea i cicli e pianifica i casi.
- Il **Tester** esegue i casi e segna l'esito di ogni passo.
- Chi sviluppa riceve il **bug** aperto dal passo fallito, con tutti i dati per riprodurlo.
- Chi approva la change legge l'esito nella **certificazione del rilascio**.
- Le stesse persone possono avere più ruoli: nei team piccoli chi scrive il caso lo esegue anche.

## Che cosa cambia dopo, in sintesi

| Passo | Che cosa nasce o si aggiorna | Chi lo vede |
|---|---|---|
| Nuovo caso salvato | Un caso in «Bozza» con la versione 1 dei passi | Il piano dei test, la cartella del rilascio |
| Pianifica casi | Tre righe nei **Casi pianificati** del ciclo | Il Tester, che trova i casi da eseguire |
| Passo fallito | Il campo **Risultato effettivo** e la possibilità di aprire un bug | Chi esegue |
| Crea il bug | Un bug collegato a caso, ciclo e change | Chi sviluppa; **Difetti trovati** nel ciclo |
| Concludi | L'esito del caso: fallito | Il ciclo, la certificazione, il gate |
| Numero di change | La riga del ciclo nella certificazione | Chi approva la change |

## Si può configurare

Il collaudo mostrato è **quello dell'esempio**. In Regia ruoli, processo del caso, campi e regole del gate sono dati dell'organizzazione e si cambiano da **Configurazione**, senza intervento dei tecnici.

- **Il modulo.** **Configurazione → Moduli → Gestione dei test** lo accende e lo spegne. Accenderlo prepara il tipo «Caso di test», il suo processo e i due ruoli.
- **Lo strumento dei test.** In **Configurazione → Gestione dei test** si sceglie quali risultati contano per certificazione, gate ed evidenze: **Regia**, **ALM/Quality Center** o **Entrambi** (il predefinito). Un'applicazione può avere uno strumento diverso dall'organizzazione, per passare da ALM a Regia un'applicazione alla volta. Nella stessa pagina si sceglie lo spazio in cui nascono i casi automatici mandati dalla pipeline (JUnit).
- **Chi scrive e chi esegue.** **Responsabile dei test** scrive casi, cartelle e cicli, esegue e configura. **Tester** esegue. I ruoli si danno a persone o gruppi in **Configurazione → Persone e accessi → Ruoli**, dove si possono creare anche **ruoli personalizzati** con i permessi «Scrivere i casi di test», «Eseguire i test» e «Configurare la gestione dei test».
- **Il processo del caso.** Il caso è un elemento con un processo di partenza (Bozza, In revisione, Pronto, più Obsoleto). In **Processi** si cambiano fasi, passaggi, chi li fa avanzare e le automazioni ([Automazioni](../automazioni.md)). Chi cura i processi senza essere amministratore lo decide **Persone e accessi → Responsabili** ([Responsabili della configurazione](../responsabili-configurazione.md)).
- **I campi.** In **Configurazione → Campi** si aggiungono campi personalizzati ai casi, come a ogni elemento. Azione, risultato atteso e dati dei passi, e le precondizioni, sono fissi. Manuale o automatico si sceglie caso per caso.
- **Le regole del gate.** In **Configurazione → Gate di rilascio** la regola **Test del change** legge gli esiti dei cicli. Si regolano:
  - **test falliti ammessi** e **test bloccati ammessi**;
  - **test eseguiti almeno (%)**, calcolato sul totale senza i non applicabili;
  - **gravità dei difetti** che contano e **difetti aperti ammessi** (un bug Bloccante pesa come critico, Alto come alto, Normale come medio, Basso come basso);
  - **servono gli esiti**: senza risultati il gate non passa.
- **I valori di partenza** sono: nessun fallito, 100% eseguiti, nessun difetto aperto di gravità alta o critica, esiti obbligatori. Con questi il caso fallito del video farebbe fallire il gate.
- **Avviso, Blocco, Spento.** Per ogni ambiente la politica del gate è una di queste tre, e ogni regola ha il suo livello. Chi approva gli override (le deroghe) del gate si sceglie in **Configurazione → Chi approva**.
- **Approvare le modifiche.** Chi cambia le regole del gate senza amministrare l'organizzazione le vede entrare in vigore solo dopo l'approvazione di un'altra persona ([Quattro occhi](../quattro-occhi.md)). Si torna a una versione precedente come spiegato in [Tornare a una versione precedente](../torna-versione.md).
- **L'AI.** Se è accesa e la funzione «Casi di test dalla story» ha un modello in **Configurazione → Intelligenza artificiale**, nella story compare **Proponi casi di test**.

Non si configura il calcolo dell'esito del caso (un passo fallito fa fallire il caso) né l'elenco degli esiti di un passo.

## Se qualcosa non torna

- **Non vedi la voce Test.** Il modulo non è acceso: chi amministra lo accende in **Configurazione → Moduli**.
- **I pulsanti Nuovo caso o Esegui mancano.** Non hai il ruolo giusto. La pagina scrive quale serve e chi può concederlo.
- **Il ciclo non si trova.** Cerca per numero di change.
- **Il caso non compare nel ciclo.** Controlla che sia nella cartella scelta e che non sia obsoleto.
- **Il passo non salva l'esito.** Il campo **Risultato effettivo** si salva quando esci dal campo: poi premi di nuovo il pulsante dell'esito se serve.
- **Hai scritto i passi mentre un collega li cambiava.** Regia non sovrascrive: ti avvisa che i passi sono cambiati.
- **La percentuale eseguita è più bassa del previsto.** I casi non applicabili non contano nel totale, quelli ancora da eseguire sì.
- **Non trovi la certificazione.** Apri il numero di change dalla pagina del ciclo: è un link.
- **Hai sbagliato un'esecuzione.** **Annulla l'esecuzione** la cancella, purché non abbia aperto bug.

## Buono a sapersi

- **Chi può fare cosa.** Scrivere casi e cicli è del Responsabile dei test, eseguire è del Tester. Chi non ha il ruolo vede lo stato e chi può concederlo.
- **Più cicli, un solo change.** Un change può avere più cicli di Regia e test set letti da ALM: si sommano nella certificazione.
- **Le versioni dei passi.** Nella scheda Passi, il pulsante delle versioni (per esempio «Mostra le 2 versioni») apre le versioni precedenti; un'esecuzione resta legata alla versione che ha usato.
- **Dove sta l'esito di un caso.** Nella pagina del caso la sezione **Esecuzioni** elenca tutte le esecuzioni, in tutti i cicli, con esito, versione, ambiente e chi le ha eseguite.
- **Un caso fallito non si «aggiusta» a mano.** Dopo la correzione si esegue di nuovo il caso: il nuovo esito va sul caso pianificato ed è quello che contano la certificazione e il gate.
- **Un caso con esecuzioni** non si toglie dal ciclo: si segna come non applicabile.
- **Chiudi il ciclo** quando il collaudo è finito: impedisce nuove esecuzioni. Si può riaprire.
- **I risultati automatici** della pipeline (formato JUnit) entrano nello stesso ciclo e contano come gli altri.
- Il titolo del bug creato dal passo ha oggi un pezzo in italiano anche nell'interfaccia inglese.

## Per approfondire

- [Gestione dei test](../test-management.md): piano, casi, cicli, regressione per rischio, casi proposti dall'AI, strumento dei test e permessi.
- [API dei test automatici](../api-test.md): come la pipeline manda i risultati JUnit.
- [ALM/Quality Center](../devsecops-alm.md): se i test restano in ALM.
- [Rilasci e certificazione](../rilasci.md): dove l'esito del ciclo arriva alla change.
- [Approvazioni](../approvazioni.md) e [Quattro occhi](../quattro-occhi.md): chi decide e chi approva le modifiche.

## Capitolo successivo

[Capitolo 8: Rischi, incidenti e conformità](08-rischi-conformita.md)

# Come funzionano gli elementi

Una richiesta, un progetto, un work package, un'epic: ognuno ha una pagina che dice come funziona. Si apre da **Configurazione → Come funzionano gli elementi** e raccoglie ciò che prima stava in pagine diverse.

- **Percorso**: le fasi, disegnate in ordine. Clicca una **fase** per vedere che cosa parte da solo quando ci si arriva e quanto ci si può restare; clicca una **freccia** per vedere che cosa serve per passare.
- **Valutazioni**: quelle che si aprono da sole sulle richieste e sui progetti, e su ogni applicazione che toccano. C'è solo dove servono.
- **Dati**: tutto ciò che si compila sull'elemento. I campi aggiunti da voi, quelli di base e le persone. Di ognuno si sceglie da quale fase è obbligatorio e da quale non si cambia più.
- **Legami**: che cosa succede agli altri elementi. Per esempio «Quando la richiesta entra in Pianificazione nasce il progetto». Ogni legame si accende o si spegne, e quasi tutti lasciano scegliere la fase.

## Cambiare qualcosa

1. Clicca la parte sottolineata e scegli.
2. In basso compare **Che cosa cambia**, a parole. Finché non premi **Metti in vigore** non succede nulla; **Torna com'era** annulla tutto.
3. **Metti in vigore** applica insieme percorso, valutazioni, dati e legami.

Il **+** tra due fasi ne aggiunge una. **Rinomina** e **Togli** stanno accanto al nome della fase scelta. Se rinomini una fase, il nome nuovo vale dappertutto: dati obbligatori, approvazioni, avvisi e legami. Se la togli, scegli dove va ciò che si trova lì.

Alcune fasi, come «Autorizzato» del change, le cerca il programma: si possono cambiare le regole, non il nome.

## Che cosa serve per passare

Ogni freccia ha una tabella: che cosa serve, chi ci pensa, entro quando e che cosa succede se manca. **Non si passa** ferma il passaggio; **Avvisa e lascia passare** lo dice e basta; **Non serve più** toglie il controllo. Lo stesso controllo può valere su più frecce: se lo cambi, la pagina dice dove cambia ancora.

## Quanto si resta in una fase

Nella fase si scrive un numero massimo di giorni lavorativi e chi avvisare se si passa il limite. Il limite non blocca niente. Senza un numero non c'è limite.

## Le valutazioni

Una riga per valutazione: per quali elementi, quando si apre, quanto tempo ha chi la compila e quanto chi risponde. Sotto il nome c'è il **questionario**, cioè le domande che fa: un clic lo apre. Se non è ancora pubblicato la riga lo dice, perché la valutazione non si apre. **Modifica** apre tutto ciò che si può cambiare, e in alto una frase dice il risultato.

- **Per quali**: tutti, o solo in certi casi. Si sceglie un dato e i suoi valori, per esempio «Dimensione: Grande, Media», e se serve un altro dato con «Oppure quando…». Sotto si legge quanti elementi riguarda oggi.
- **Quando si apre**: alla nascita, entrando in una fase, dopo un'altra valutazione, oppure **appena lo si dichiara**: se il dato c'è già si apre subito, se arriva dopo si apre in quel momento.
- **Un altro caso**: la stessa valutazione si può aprire in momenti diversi per motivi diversi.
- **Serve per passare a**: la fase in cui non si entra finché è aperta. Il passaggio aspetta tutte le valutazioni obbligatorie, non solo questa.
- **Se qualcuno è in ritardo**: si avvisa sempre chi deve farlo; si può aggiungere il responsabile del team e altri ruoli, dopo i giorni che scegli.

**Aggiungi una valutazione** propone quelle che l'organizzazione ha già. Per usare un altro questionario o altri esiti c'è **Cambia il questionario o gli esiti**, in fondo a «Modifica»; le domande si scrivono in **Configurazione → Valutazioni**. Tempi e persone valgono ovunque quella valutazione si usi; quelle già aperte tengono il termine che hanno.

## Se un dato bloccato è sbagliato

Accanto a ogni dato bloccato si sceglie che cosa succede se poi si scopre un errore:

- **Si torna indietro e si riapprova**: l'elemento torna alla fase in cui il dato si cambia, con «Correggi la fase». È la scelta giusta per ciò che ha pesato sulla decisione, come le stime. Vale anche dove nessuno ha ancora scelto.
- **Si corregge con motivazione**: la fase non cambia. Chi ha uno dei ruoli scelti (di partenza Demand manager e PMO) trova **Correggi** accanto al dato, vede il valore di prima e quello nuovo e scrive il motivo. È la scelta giusta per gli errori di scrittura, come l'unità richiedente sbagliata.

Una correzione resta nella storia e nel registro con prima, dopo, chi, quando e perché. Chi aveva approvato riceve un avviso; per l'unità richiedente lo riceve anche la Finanza, perché i budget nuovi seguono l'unità nuova e quelli già collegati restano dove sono finché la Finanza non li sposta. Un dato obbligatorio si corregge, non si svuota. Su una scheda chiusa o in approvazione non si corregge niente.

Chi amministra l'organizzazione corregge qualunque dato, sempre con il motivo.

## Moduli spenti

La pagina segue i moduli accesi in **Configurazione → Moduli**. Con un modulo spento i suoi elementi non compaiono, i suoi legami non agiscono e nessun controllo aspetta dati che nessuno può scrivere. Le regole restano salvate e tornano a valere quando il modulo si riaccende.

## Chi può farlo

Chi amministra i processi cambia percorso e legami; chi amministra i campi cambia i dati aggiunti. Chi ha un solo dei due permessi legge il resto senza poterlo cambiare. L'**Editor completo** resta per i casi particolari: condizioni scritte a mano, versioni, date di entrata in vigore.

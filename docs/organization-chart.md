# L'organigramma e chi dà i pareri

L'organigramma sta in **Configurazione → Organizzazione → Organigramma**. Lo legge ogni persona dell'organizzazione. Lo modifica chi amministra o chi è nominato **Gestore organizzazione** in **Persone → Responsabili**; chi gestisce i budget lo legge e basta. Chi guida un reparto trova il suo in **Il mio reparto**, nel menu **Personale**: la scheda si apre da sola, con le persone, gli incarichi e i ruoli che può dare. Se ne guida più d'uno la voce è **I miei reparti**.

L'organigramma dà anche dei permessi: chi guida un reparto ne modifica le richieste. Per questo il gestore può nominare gli altri ma non sé stesso, e chi vede il lavoro di un reparto lo decide solo chi amministra.

Se lavori per conto tuo puoi farne a meno: nessuna parte di Regia pretende dei reparti.

## Creare i reparti

- **A mano.** **Aggiungi reparto** chiede il nome e, se vuoi, sotto a chi sta, il tipo, il responsabile e il codice. Il responsabile si può assegnare dopo.
- **Da un file.** **Importa** legge un CSV con le colonne `nome;codice;padre;tipo;responsabile;referente`. Prima mostra l'anteprima, riga per riga; scrive solo quando confermi. I reparti si riconoscono dal codice: rileggere lo stesso file non crea doppioni.

Toccando un riquadro si apre la scheda del reparto: chi lo guida, le persone, i pareri che dà. Da lì si modifica, si sposta, si aggiunge qualcosa sotto o si archivia. Con il mouse si può anche trascinare un riquadro su un altro: Regia propone lo spostamento e aspetta la conferma.

**Prepara una riorganizzazione** serve per i cambi grandi: si preparano a parte e si applicano insieme.

La riga **Da completare** dice quanti reparti sono senza responsabile e quanti pareri sono da assegnare.

## Chi dà i pareri

Alcune richieste hanno bisogno di un parere: privacy, sicurezza, conformità, architettura, infrastruttura. **Chi dà i pareri** chiede per ognuno quale reparto lo dà.

- **Da assegnare**: la richiesta si apre, il parere aspetta e chi amministra riceve un avviso. Quando scegli il reparto, i pareri che aspettano passano a lui.
- **Un reparto**: il parere arriva a chi ne fa parte.
- **Da noi non serve**: il parere non si chiede più. Quelli già dati restano.

Chi amministra non è messo in nessun reparto, gruppo o comitato: se un passaggio non ha nessuno, Regia lo segnala.

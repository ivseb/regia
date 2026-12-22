# Discovery e Vision

*Capitolo 13 · Per chi conduce interviste, prepara i BR o prende in carico i progetti*

[![Guarda il video di Discovery](video/13-discovery.it.jpg)](video/13-discovery.it.mp4)

[Trascrizione del video](video/13-discovery.it.vtt) · [English](en/13-discovery.md)

## Parti da un problema

In **Personale → Discovery** scegli **Nuova Discovery**. Scrivi il risultato desiderato e crea lo spazio privato. Ad esempio, «Ridurre i tempi di verifica delle vulnerabilità e migliorare la qualità delle richieste». Se non trovi il modulo, chi amministra l’organizzazione può attivarlo in **Configurazione → Moduli** e abilitare i creatori in **Discovery → Configurazione Discovery**.

In **Partecipanti**, in alto a destra, cerca la persona e scegli cosa potrà fare. Puoi cambiare il ruolo o revocare l’invito. Gli aggiornamenti compaiono nell’elenco delle Discovery.

| Ruolo | Azioni consentite |
| --- | --- |
| Lettore | Legge il materiale condiviso e può interrogare l’assistente per uso personale se disponibile. |
| Collaboratore | Aggiunge note, incontri, file e piste, prepara bozze e aggiorna le schede ancora da verificare. |
| Collaboratore con facoltà di pubblicare | Conferma versioni e prepara il passaggio a Demand e progetti, nei limiti del ruolo nella destinazione. |
| Titolare | Gestisce anche partecipanti e archiviazione. |
| Amministratore | Può creare spazi e configurare il modulo. Con identificativo e motivazione può ottenere accesso straordinario per 15 minuti, registrato, anche alle fonti personali. |

## Adesso: che cosa volete capire

La Discovery si apre su **Adesso**. In alto scrivi una nota in qualunque momento: basta il testo, la prima riga fa da titolo. Le parti sotto compaiono quando hanno qualcosa da dirti.

1. In **Che cosa volete capire** scrivi le domande a cui volete rispondere, una per volta. Ad esempio, «Chi decide che cosa è urgente?». Con **Cambia l’ordine** metti in cima le più importanti.
2. Apri una domanda per scrivere **Quello che sappiamo** e indicare a che punto siete: *Ne sappiamo poco*, *Da decidere* o *Chiaro*.
3. In **Le piste** segna che cosa provare: una persona, un ufficio, un fornitore, un ex collega, un documento o un’ipotesi vostra. Dopo averci provato scegli **Com’è andata?** e indica se è fatta, se aspetti una risposta o se ti hanno mandato da qualcun altro. In questo caso la nuova pista resta collegata a quella che l’ha suggerita.
4. **Per te oggi** ricorda gli incontri vicini, le risposte che aspetti da giorni e le scelte da fare. **Ultime novità** mostra che cosa hanno cambiato i colleghi.

Se un collega modifica lo stesso testo mentre scrivi, il tuo non va perso: leggi la versione nuova e scegli quale tenere.

## Incontri e materiale

Con **Aggiungi** prepari un incontro, carichi un file o incolli un testo.

- **Un incontro** ha le persone, la data e le domande da fare, da spuntare mentre parlate. Le note si scrivono nella stessa pagina. Se la call è stata trascritta, carica lì il file `.vtt`: i minuti e chi parla restano nel testo.
- **Un file** può essere Word, PDF, testo o trascrizione, fino a 16 MB. L’originale resta disponibile accanto al testo estratto. Le immagini e i PDF fatti di sole scansioni non diventano testo.
- **Cerca** trova una parola in tutto il materiale che puoi leggere e apre il punto esatto. Puoi filtrare per tipo e per persona.

Una nota con **La vedo solo io** resta tua. Tutto il resto è del gruppo, compreso chi verrà invitato dopo. In fondo a ciò che hai scritto trovi **Condividi con il gruppo**, **Rendi visibile solo a me** ed **Elimina**. Per divulgare solo una parte di un colloquio privato scrivi una nota separata.

## Vision e iniziative

1. In **Vision** descrivi risultato, benefici, perimetro ed esclusioni. In **Approfondimenti** separa domande aperte e decisioni. In **Analisi** raccogli requisiti, alternative, vincoli e dipendenze.
2. Per usare l’**Assistente AI**, scegli lo scopo e le fonti. Controlla cosa autorizzi a inviare al modello, inclusi obiettivo e contributi confermati. Puoi interrompere l’elaborazione. Verifica le citazioni, scegli **Rivedi come bozza** e correggi il testo. La conferma è una decisione umana.
3. Con **Analisi personale** puoi selezionare anche le tue fonti riservate. I risultati che includono contesto aziendale o materiale personale rimangono nella tua sessione e non hanno il comando per pubblicarli. Per le proposte condivise seleziona solo fonti comuni. Le schede salvate sono versionate ed esportabili in PDF e DOCX.

## Cosa trova il contesto aziendale

L’**analisi personale con contesto automatico** parte dall’obiettivo, dalle fonti selezionate e dalle schede confermate. Regia cerca nei moduli attivi con i tuoi permessi. Apri **Mostra le fonti e gli estratti** per controllare i risultati prima dell’invio al modello. La ricerca iniziale non richiede una chiamata al modello.

- In Architettura e Documenti cerca applicazioni, capability, dipendenze ed estratti della documentazione.
- Nello storico cerca elementi pertinenti come Demand, progetti, requisiti, attività, incidenti, rischi, test e change. Per le applicazioni trovate può aggiungere ultimo rilascio, versioni in produzione e CVE aperte.
- Delle altre Discovery attive a cui partecipi considera l’obiettivo e la Vision confermata. Le interviste di quegli spazi restano escluse, anche quando chi esegue l’analisi è amministratore.
- Per il codice servono un amministratore e DevSecOps attivo. In **Configurazione Discovery** inserisci un repository per riga. Usa `organizzazione/repository` per un collegamento GitHub esistente. Per un progetto pubblico incolla l’indirizzo completo, per esempio `https://github.com/organizzazione/repository`. Questa seconda modalità legge il codice senza credenziali, è soggetta alla quota pubblica di GitHub e non configura la raccolta delle pipeline.
- La selezione automatica privilegia i collegamenti confermati alle applicazioni, poi i nomi pertinenti. Un solo repository autorizzato viene considerato direttamente. Puoi scegliere un repository, cercare un percorso preciso o escludere il codice. Nella domanda puoi indicare un file o una funzione. Per i repository pubblici fai clic sulla citazione per vedere la riga nella revisione esaminata.

La ricerca automatica interroga al massimo tre repository. Per ciascuno legge fino a otto file sul ramo principale, segue fino a due passaggi tra riferimenti e propone fino a tre estratti con revisione e numero di riga. Sono indizi per l’analisi. Un risultato vuoto non esclude un impatto. Se cambiano le fonti, il codice o i permessi, aggiorna i riscontri e rileggili.

### Guidami

Apri **Guidami** in una Discovery. Il pannello suggerisce il prossimo passo in base al materiale raccolto. Puoi scrivere «Apri la Vision» per cambiare vista senza chiamare il modello. Autorizza l’invio per la chat e chiedi «Quali domande fare al responsabile dei sinistri?». Verifica le fonti citate. La chat usa fino a 20 fonti comuni recenti. Le note private vanno selezionate nell’analisi personale della pagina.

Con **Usa il mio messaggio come nota privata** trovi il testo già scritto nella nota, visibile solo a te finché non la condividi. Per la **bozza del gruppo** Regia esegue un’analisi separata con obiettivo, schede confermate e fonti comuni. La chat, il codice e i riscontri personali restano esclusi. Rileggi, modifica e salva la bozza. Conferma e passaggio a Demand restano decisioni umane. Chiudendo la chat locale perdi i messaggi della sessione.

L’assistente è facoltativo. Se è indisponibile, controlla il consenso in **Configurazione Discovery**, l’attivazione dell’AI per l’organizzazione, la funzione **Bozze** e il budget. Per sospendere solo i suggerimenti di Discovery usa le impostazioni del modulo. Disattivare **Bozze** sospende anche la generazione dei BR e delle altre bozze aziendali. Se Regia segnala un problema di fatturazione, verifica il credito presso il fornitore. Puoi continuare a lavorare manualmente.

## Due proposte, due esiti

![Il Demand sulle vulnerabilità è approvato. Il BR guidato è da integrare.](img/13-discovery.it.jpg)

In **Iniziative** crea un candidato per ciascuna decisione indipendente. Salva il BR con requisiti e criteri, eventuali applicazioni, stima e piano preliminare. Le date dei work package disegnano il Gantt. Confermare il contenuto significa che lo hai verificato. L’approvazione spetta ancora al processo Demand.

Seleziona le proposte confermate e scegli **Prepara i Demand**. Rivedi il testo in uscita, l’unità, lo sponsor e la riservatezza delle nuove richieste. Con **Salva in Demand** crei bozze. Completa i campi obbligatori, invia e segui le regole aziendali per stime, budget e approvazioni. Le nuove richieste seguono i permessi di destinazione. Le trascrizioni, i riferimenti interni e l’elenco dei partecipanti restano nella Discovery. Controlla anche il testo libero prima di pubblicare.

Per un Demand riservato, assegna ai referenti le autorizzazioni per il Demand. L’invito alla Discovery vale solo nello spazio di lavoro. I nuovi progetti nati dalla richiesta riservata ne ereditano la visibilità, compresi piano e work package. Se un progetto esistente ha una visibilità diversa, Regia ferma il trasferimento. Per i progetti creati in precedenza verifica i permessi con l’amministratore.

- **Vulnerabilità approvato**. Apri il progetto generato dal processo oppure crealo o collegalo se previsto. Con **Consolida nel progetto** verifica il BR approvato, associa i work package già esistenti, creane di nuovi o escludili. La conferma applica il trasferimento una volta sola. In presenza di condizioni aperte, risolvile nel Demand.
- **BR guidati sospeso**. Lascia la prima iniziativa invariata. Integra il secondo BR con **Nuova versione**, conferma e aggiorna la stessa richiesta quando modificabile. Restano la versione valutata e il nuovo testo. Riprendi l’iter dal Demand.
- **Testo cambiato nel Demand**. Confronta la richiesta con la versione pubblicata. Regia blocca la sovrascrittura e il trasferimento automatico di contenuti diversi da quelli valutati.

Archiviare la Discovery conserva la storia. Disattivare il modulo nasconde il relativo spazio. Le richieste e i progetti già creati proseguono autonomamente e mantengono le proprie autorizzazioni.

[Torna alle guide](README.md)

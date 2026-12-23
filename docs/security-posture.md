# Sicurezza in sintesi

La pagina per chi risponde della sicurezza delle applicazioni e non vuole leggere elenchi di codici. Sta in **DevSecOps → Sicurezza in sintesi**. Ogni riga è una cosa da sapere o da decidere; una riga senza niente da dire non compare. Aprendola si vedono le applicazioni, chi ne risponde e che cosa si può fare subito.

| Riga | Che cosa vuol dire | Che cosa si può fare |
|---|---|---|
| Problemi già usati in attacchi | la vulnerabilità è nel catalogo KEV della CISA ed è ancora aperta | sollecitare chi ne risponde, o decidere sulla deroga chiesta |
| Richieste di accettare un rischio | una deroga aspetta una risposta | accettare (anche con una data più vicina), rifiutare, chiedere chiarimenti |
| Problemi dichiarati senza effetti | qualcuno ha detto «non ci riguarda» o «falso positivo» e serve una seconda persona | confermare o dire perché va corretto |
| Versioni senza il via libera | una versione è andata in produzione senza chiedere al gate, o nonostante il no | chiedere spiegazioni, segnare come vista |
| Rischi accettati in scadenza | una deroga scade entro un mese | rinnovare, chiudere, lasciar scadere |
| Applicazioni non controllate del tutto | manca, o è vecchio, un controllo su componenti, codice, password nel codice o prova di attacco | chiedere il controllo |
| Collegamenti che non mandano più dati | i numeri della pagina potrebbero essere vecchi | aprire i collegamenti |
| Problemi corretti in tempo | la quota di ciò che scadeva nel periodo, con dodici mesi di andamento | guardare i numeri |

Se le applicazioni sono più di dieci si vedono le prime: le altre si aprono con **Mostra altre** o si trovano scrivendo il nome.

I filtri (area, applicazioni importanti o tutte, chi le sviluppa, periodo) restano nell'indirizzo e si possono salvare con un nome. Sono **importanti** le applicazioni con criticità critica o alta e quelle che sostengono una funzione critica. Se alcune applicazioni non hanno una criticità, la pagina lo dice.

Una decisione si vede subito e parte dopo sei secondi: fino ad allora si annulla. Chi chiude la pagina prima ha comunque deciso.

## Il report

**Crea report** ripete ciò che si stava guardando, con gli stessi filtri: si salva in PDF o si apre come foglio di calcolo. **Ricevilo ogni mese** manda un avviso il primo di ogni mese, con il collegamento al report già filtrato.

## Dove usiamo un componente

Quando esce una notizia su un componente, **Dove usiamo…** dice in quali applicazioni c'è. Dice anche di quali applicazioni non si può escludere, perché manca l'elenco dei componenti di qualche parte: «non risulta» non vuol dire «non c'è».

## Le mie applicazioni

La pagina di chi risponde di un'applicazione, in **DevSecOps → Le mie applicazioni**: che cosa ha chiesto la sicurezza (con la risposta lì accanto), che cosa scade e che cosa manca, applicazione per applicazione. La vede chi guida un team proprietario, anche senza il permesso di leggere le vulnerabilità di tutti; serve comunque quello di leggere gli elementi.

Gli avvisi e le domande della sicurezza arrivano al referente del team. Se il team non ne ha uno, arrivano a tutti i suoi componenti di oggi; se l'applicazione non ha un team, solo a chi aveva chiesto l'eccezione.

## Quanto essere severi

In **Configurazione → Regole delle vulnerabilità**, scheda «Scadenze», tre livelli pronti riempiono le regole: **Prudente**, **Equilibrato**, **Essenziale**. Prima di salvare si vede quante vulnerabilità di oggi risulterebbero scadute. Poi si può cambiare ogni valore. Nelle organizzazioni che c'erano già non cambia niente finché qualcuno non salva.

- **Problemi già usati in attacchi**: giorni per correggere, contati da quando si sa. Vale la data più vicina fra questa e quella della tabella.
- **Seconda persona**: da una gravità in su, «non ci riguarda» e «falso positivo» aspettano la conferma di un'altra persona della sicurezza. Fino alla conferma il problema resta aperto, la scadenza corre e il gate lo conta. Se la seconda persona non è d'accordo, scrive perché e chi l'ha dichiarato riceve un avviso. La regola vale per ciò che si dichiara da quando è accesa.

Nel gate di rilascio la regola **Rilievi del codice** ferma una versione con password nel codice, difetti gravi, configurazioni insicure o licenze non ammesse. Guarda l'analisi di quella versione o dello stesso commit, mai quella di un altro. Con «Se questa versione non è stata analizzata» un'analisi mancante non passa inosservata.

## Chi vede e chi decide

| Chi | Che cosa |
|---|---|
| Chi legge le vulnerabilità (`vuln.read`) | la sintesi, la ricerca di un componente e il report |
| Sicurezza (`devsecops.vuln`) | anche solleciti, domande, «Ho visto» e la conferma da seconda persona, mai su ciò che ha dichiarato |
| Chi è indicato per approvare le deroghe | la decisione, dalla sintesi se la vede o da «Da fare» |
| Chi guida il team proprietario | «Le mie applicazioni» e le risposte |
| Amministratore dell'organizzazione | tutto, «d'ufficio» con la motivazione: vedi [L'amministratore agisce d'ufficio](admin-ex-officio.md) |

Le applicazioni riservate compaiono solo a chi le può vedere, anche nei numeri.

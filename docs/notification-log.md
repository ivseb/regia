# Registro delle informazioni e notifiche degli incidenti

Questa guida spiega due cose di Governo → Rischi e incidenti:

- le **entità** del registro delle informazioni DORA e il loro export;
- le **notifiche** degli incidenti: obbligatorie secondo DORA e NIS2, oppure volontarie.

Serve a chi amministra il rischio ICT (Risk manager) e a chi gestisce gli incidenti (Incident manager).

I riferimenti normativi e le strutture dei modelli sono **da verificare** sul testo vigente e sulle indicazioni dell'autorità, come gli altri contenuti di partenza. Regia prepara il registro e le bozze; non invia niente all'autorità.

## Entità del gruppo
Il registro delle informazioni non elenca solo fornitori e contratti. Dice anche:

- quale entità lo tiene;
- quali entità finanziarie del gruppo sono nel perimetro;
- quali di queste usano ciascun contratto con i fornitori ICT.

**Rischi e incidenti → Entità del gruppo** elenca le entità. Le vedono tutti; le modifica solo chi ha il ruolo Risk manager. Per ogni entità si scrive:

- **codice LEI**: 20 caratteri, 18 lettere maiuscole o cifre e 2 cifre di controllo. Regia controlla il formato come per i fornitori, e due entità non possono avere lo stesso LEI;
- **nome** e **paese** (codice ISO di due lettere, per esempio IT);
- **tipo di entità finanziaria**: Regia propone le categorie di DORA (ente creditizio, istituto di pagamento, impresa di assicurazione…), ma il campo resta libero;
- **autorità competente**, per esempio Banca d'Italia o IVASS;
- **È l'entità che tiene il registro**: una sola per organizzazione. Se lo segni su un'altra, la precedente lo perde;
- **entità madre**: il LEI e, se la madre non è nel registro, anche il nome. Se è nel registro basta il LEI, e il nome si legge da lì;
- **inclusa nel perimetro dal** ed **esclusa dal perimetro dal**. Un'entità uscita dal perimetro non si cancella: si registra la data di esclusione, e l'elenco la segna «fuori perimetro».

**Quali entità usano un contratto.** Si sceglie nel contratto del fornitore, in fondo al modulo: **Entità che usano il contratto**. Nella scheda del contratto la riga **Usato da** le elenca. Nella scheda Entità del gruppo ogni entità mostra i contratti che usa.

## Export del registro
Il registro delle informazioni si esporta in CSV dalla scheda **Fornitori ICT** (sezione «Registro delle informazioni»), con le colonne che scegli. Le righe possono essere:

| Una riga per | Che cosa contiene |
| --- | --- |
| contratto | un accordo con il suo fornitore; le colonne delle entità elencano quelle che lo usano |
| fornitore | un fornitore, con il primo contratto per scadenza |
| entità | un'entità del registro: è l'elenco delle entità nel perimetro |
| entità e contratto | ogni contratto che un'entità usa: chi usa quali servizi ICT |

Il gruppo di colonne **Entità** comprende:

- LEI e nome dell'entità che tiene il registro, ripetuti su ogni riga;
- LEI, nome, paese, tipo, autorità competente dell'entità;
- date di inclusione ed esclusione;
- LEI e nome dell'entità madre.

Nella scheda Entità del gruppo due pulsanti scaricano gli export più comuni già pronti: **Elenco delle entità** ed **Entità e contratti usati**.

## Notifiche degli incidenti
**Quali regimi valgono.** Il regime dell'organizzazione sono gli schemi attivi in **Rischi e incidenti → Configurazione**:

- **DORA** per le entità finanziarie;
- **NIS2** per i soggetti essenziali e importanti.

Un'organizzazione che non è un'entità finanziaria spegne lo schema DORA, e viceversa.

**Notifiche obbligatorie.** Quando classifichi un incidente, ogni schema con esito positivo crea le sue notifiche con le scadenze:

- **DORA**, incidente grave: notifica iniziale entro 4 ore dalla classificazione e non oltre 24 dalla rilevazione; relazione intermedia entro 72 ore dall'invio della notifica iniziale; relazione finale entro un mese dalla relazione intermedia;
- **NIS2**, incidente significativo, verso il CSIRT (in Italia CSIRT Italia, presso l'ACN):
  - preallarme entro 24 ore da quando se ne è venuti a conoscenza;
  - notifica dell'incidente entro 72 ore;
  - relazione finale entro un mese dalla notifica.

  Il CSIRT può chiedere anche una relazione intermedia. Se l'incidente è ancora in corso alla scadenza della relazione finale, si invia una relazione sui progressi.

Le scadenze si vedono nella notifica e nell'orologio della vista di crisi. Una tappa che parte dall'invio della precedente ha la scadenza solo quando registri quell'invio.

**Precompila dal modello.** Apri una notifica (**prepara** o **riprendi la bozza**) e premi **Precompila dal modello**. Funziona senza AI, e Regia prepara la bozza in Markdown con i dati dell'incidente:

- chiave, rilevazione, descrizione, applicazioni colpite;
- classificazione e criteri soddisfatti, impatto, misure dalla timeline, stato;
- postmortem e azioni correttive.

Chi notifica, il LEI, il tipo e l'autorità competente vengono dall'entità che tiene il registro.

Ogni campo è **compilato** (dai dati), **da verificare** (dedotto da Regia) o **mancante**. I campi mancanti dicono da dove si ricavano, per esempio gli indicatori di compromissione o la categoria del soggetto NIS2. Il messaggio sotto il pulsante dice quanti campi mancano e a chi va la notifica.

I modelli sono quattro:

- **DORA** segue il modello ufficiale (allegato I del Reg. di esecuzione (UE) 2025/302), come la bozza con l'assistente ([Intelligenza artificiale](ai.md));
- **NIS2** ha una struttura per campi nostra, ricavata dall'art. 23 della direttiva: informazioni generali, preallarme, notifica dell'incidente, relazione finale. La tappa della notifica sceglie fin dove arrivare;
- **minaccia informatica significativa** (DORA) e **notifica volontaria** (NIS2) hanno una struttura nostra, descritta sotto.

Le strutture nostre non sono moduli ufficiali: contenuti e riferimenti sono marcati «da verificare».

Completa e correggi il testo, poi **Salva la bozza**. Quando la notifica è partita dal canale dell'autorità, registra l'invio con **Registra l'invio**: da lì partono le scadenze delle tappe successive.

## Notifiche volontarie
Nelle notifiche dell'incidente, chi gestisce gli incidenti trova la sezione **Notifiche volontarie**:

- **DORA · minaccia informatica significativa** (art. 19, par. 2): una minaccia che può interessare il sistema finanziario, gli utenti o i clienti, anche se non c'è stato un incidente grave. Si propone se lo schema DORA è attivo e l'incidente non è grave secondo DORA. Altrimenti la notifica è già obbligatoria;
- **NIS2 · notifica volontaria** (art. 30): incidenti non significativi, minacce informatiche e quasi incidenti. Vale anche per chi non è soggetto alla direttiva, quindi non serve lo schema NIS2 attivo. Si propone se l'incidente non è significativo secondo NIS2.

Una minaccia o un quasi incidente si registra come incidente, anche senza impatto, e da lì si prepara la notifica volontaria.

**Prepara la notifica volontaria** crea la notifica. Non ha scadenza: non entra nei promemoria, e una riclassificazione non la tocca. Per il resto si prepara come le altre: **Precompila dal modello**, bozza, invio registrato a mano, oppure **Dichiara non dovuta** con il motivo.

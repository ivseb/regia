# Campi personalizzati: calcolati e tipo di intervento

I campi personalizzati sono i dati che la tua organizzazione aggiunge agli elementi (richieste, progetti, applicazioni…). Si gestiscono in **Configurazione → Campi**. Questa pagina racconta tre cose che servono a chi lavora in un'organizzazione regolata: il **campo calcolato**, il **tipo di intervento** e i **nomi della criticità** scelti dall'azienda.

## Il campo calcolato

Un campo calcolato non si scrive: il suo valore si ricava da altri campi della stessa scheda e si aggiorna da solo quando quelli cambiano (alla creazione, alla modifica, e anche quando lo scrive una regola o una valutazione). Si crea scegliendo il tipo di dato **Calcolato**. Ci sono due forme.

### Tabella a due entrate

L'esempio che l'ha fatto nascere: la **classe di sicurezza** di un progetto si ricava da una tabella che incrocia il **tipo di intervento** con la **criticità** dell'applicazione.

| Tipo di intervento | Criticità alta | Criticità media | Criticità bassa |
|---|---|---|---|
| Nuovo | Classe 1 | Classe 1 | Classe 2 |
| Evolutivo maggiore | Classe 1 | Classe 2 | Classe 3 |
| Evolutivo minore | Classe 2 | Classe 3 | Classe 3 |
| Correttivo | Classe 3 | Classe 3 | Classe 3 |

(I valori sono un esempio: la tabella è quella della tua organizzazione.)

Come si fa:

1. Crea i due campi a elenco (per esempio «Tipo di intervento» e «Criticità») e associali al tipo di elemento.
2. Crea il campo «Classe di sicurezza» con tipo **Calcolato**, scegli **Tabella a due entrate**, indica il campo delle righe e quello delle colonne.
3. Scrivi i valori possibili del risultato, uno per riga (Classe 1, Classe 2, Classe 3).
4. Nella griglia scegli, in ogni casella, il risultato. Una casella vuota dà un valore vuoto. Sul telefono la griglia scorre dentro il suo riquadro.

Righe e colonne devono essere campi a elenco con un solo valore. La criticità dell'applicazione collegata non è una dipendenza diretta: se serve, si copia in un campo della scheda (con una regola o con l'esito di una valutazione) e il calcolo parte da lì.

### Percentuale di un altro campo

Alcune stime sono una parte di un'altra: il collaudo vale il 25% dello sviluppo. Scegli **Percentuale di un altro campo**, il campo numerico di partenza (un numero, una durata o un importo, anche un altro campo calcolato) e la percentuale: fissa oppure scritta in un altro campo numerico. Il risultato è un numero.

### Cosa vedi nella scheda

Il valore calcolato mostra da dove viene («Calcolato da Tipo di intervento × Criticità», oppure «Calcolato: 25% di Stima sviluppo»). Nei moduli di creazione non compare: si ricava quando l'elemento è salvato. Si può cercare e filtrare come gli altri campi (`classe_sicurezza: "Classe 1"`).

### Forzare il valore

A volte una persona ha ragione di decidere diversamente dalla tabella. Scrivere a mano il valore non si può; si usa **Forza il valore**: si sceglie il valore e si scrive il **motivo** (obbligatorio). Il motivo resta nella scheda sotto il valore, nella storia dell'elemento e nel registro di audit. Finché è forzato, il valore non cambia anche se cambiano i campi da cui dipende. **Torna al calcolo** toglie la forzatura e il valore si ricalcola.

### Limiti

- Se cambi la tabella, gli elementi già salvati si ricalcolano alla prossima modifica di uno dei campi da cui dipendono, non tutti insieme.
- Una formula non può creare giri: un campo non può dipendere, anche passando da altri campi calcolati, da se stesso.
- Esportando i campi in JSON, le caselle della tabella viaggiano per **nome** delle opzioni, così il file passa da un'organizzazione all'altra.

## Il tipo di intervento

Il modello di partenza dei progetti porta il campo **Tipo di intervento** (nuovo, evolutivo maggiore, evolutivo minore, correttivo). È un campo come gli altri: lo rinomini, cambi le opzioni o lo togli dal tipo in **Configurazione → Campi**. Se esiste già un campo con la chiave `tipo_intervento`, il modello non lo tocca.

Per ora il campo sta sul **progetto**. Il **rilascio** pianificato non è un elemento con una scheda di campi (è un record del modulo DevSecOps), quindi un campo personalizzato non vi si può associare.

## I nomi della criticità delle applicazioni

Le applicazioni hanno quattro livelli di criticità. In **Configurazione → Applicazioni: nomi della criticità** l'organizzazione sceglie come chiamarli («Tier 1», «Tier 2»…). I nomi compaiono nel catalogo, nelle schede, nei moduli e nella tabella dei tempi delle vulnerabilità. Un nome lasciato vuoto resta quello di sistema. I tempi di correzione e le regole delle vulnerabilità non cambiano: usano sempre i livelli di sistema. Serve il permesso di gestire il catalogo di architettura, o essere amministratore.

Vedi anche: [Vulnerabilità](vulnerabilities.md), [Azioni pronte](ready-actions.md).

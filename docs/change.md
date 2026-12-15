# Il change di esercizio

Il change è la modifica che porta in produzione una nuova versione di un'applicazione. In Regia è un elemento come gli altri, con la sua chiave (CHG-12), il suo processo, i suoi responsabili e la sua storia.

## Come nasce

- Lo crei tu da Regia (`POST /api/v1/changes`): chi lo crea ne diventa il responsabile del change. Se indichi un numero tuo (quello di un altro strumento), il change prende quel numero e la chiave CHG-n resta come nome alternativo.
- Nasce da solo quando una pipeline dichiara un rilascio con un numero di change che Regia non conosce.
- I change che c'erano già prima ricevono il loro elemento al primo uso del modulo. Quelli con rilasci in produzione sono già «Chiuso», gli altri «Registrato». Il passaggio si può ripetere senza effetti.
- Un change «Registrato» che arriva in produzione senza essere autorizzato in Regia è passato per un'altra via: la fase della richiesta, un sistema esterno, una forzatura. Si chiude da solo, e la certificazione dice come è passato.

## Il percorso

Registrato, In autorizzazione, Autorizzato, In attuazione, In osservazione, Consegnato all'esercizio, Chiuso. Fuori percorso: Respinto, Annullato, Rollback eseguito.

1. Per chiedere l'autorizzazione servono la classe (standard, normale, emergenza), l'inizio della finestra e la strategia di rollback. Il rischio si calcola da impatto ed esposizione.
2. Un change che segue un modello standard valido si autorizza subito, senza richiesta. Altrimenti decide il responsabile dell'applicazione, oppure il comitato se la politica di approvazione lo prevede.
3. Quando è autorizzato, il gate di rilascio lo accetta senza richiesta di demand e senza forzature. Se il change viene annullato o respinto, l'autorizzazione si toglie.
4. Il rilascio in produzione porta il change da solo in «In attuazione» e poi «In osservazione». Un rilascio in un altro ambiente non lo muove.
5. In osservazione si registrano le verifiche dopo il rilascio (esito, nota, chi e quando). L'elenco di partenza si può cambiare nelle impostazioni.
6. Per consegnarlo all'esercizio servono: verifiche tutte chiuse e nessuna negativa, un responsabile in esercizio, l'esito del change. Poi si chiude.
7. Se qualcosa va male si fa il rollback, con una motivazione: l'esito diventa «Rollback eseguito».

## Chi fa cosa

- Responsabile del change: lo segue dall'inizio alla fine.
- Responsabile dell'applicazione: autorizza e registra le verifiche.
- Responsabile in esercizio: lo prende in carico alla consegna.

## La certificazione

La certificazione del rilascio mostra anche il fascicolo del change: classe, rischio, finestra, come è stato autorizzato (e da chi), le decisioni, le sedute, le condizioni ancora aperte, le verifiche, l'eventuale rollback e la consegna. Le certificazioni già emesse restano come erano.

## Cosa serve sapere

- I nomi delle fasi non vanno cambiati nell'organizzazione: Regia li usa per muovere il change da sé.
- Il catalogo dei modelli standard è in **Configurazione → Change → Modelli**. Dal CAB puoi aprirlo e verificare la condizione del modello. Una bozza o un modello sospeso non autorizzano il passaggio.

## Come preparare una decisione del CAB

Apri **CAB e sedute** dal calendario dei change o dalla pagina dei rilasci. Il percorso `/change/cab` richiede Change e CAB attivi. Funziona anche con Demand disattivato. Gli organi, i componenti, i voti, i verbali e le regole di quorum restano quelli configurati nell'organizzazione. I comitati di portafoglio restano nel loro percorso.

1. Dalla scheda del change scegli **Fascicolo CAB**. Se sei tra i partecipanti, trovi i punti ancora aperti anche in **Da fare → Fascicoli da esaminare in CAB**. La seduta mostra lo stesso fascicolo accanto alla decisione.
2. Controlla classe, rischio, responsabili, scadenze, finestra, conflitti, strategia di ritorno e motivazioni. Per ogni versione guarda le prove disponibili, le firme UAT richieste, le attestazioni di inclusione e l'installazione attuale. Apri **Versione e prove** per verificare l'artefatto. Un dato assente resta da verificare.
3. **Segna come esaminato** salva il tuo riferimento personale. L'approvazione è un'azione separata. Dopo una variazione trovi le sezioni aggiornate dal tuo ultimo esame. La seduta registra l'impronta della versione valutata. Se la versione è cambiata nel frattempo, aggiorna e rileggi il fascicolo prima di riprovare.
4. Registra le presenze prima di deliberare. Se manca il quorum lascia il punto senza esito e verbalizza il motivo per riprenderlo alla seduta successiva. Un rinvio deliberato richiede a sua volta quorum e motivazione. Per i punti informativi vale la regola di presa d'atto già prevista.

Integrazioni e segreteria possono usare `/api/v1/devsecops/cab` con le stesse autorizzazioni della seduta. `GET /files/{ref}` accetta la chiave e il numero del change. `POST /files/{ref}/review` riceve `version`. Su `POST /meetings/{id}/items/{element}/decision` per un change invia la stessa impronta in `evidence_version`. Un valore superato o mancante restituisce 422. I riferimenti ai ticket CVE sono riservati a chi può leggere le vulnerabilità.

## Tre percorsi dimostrativi ripetibili

Usa un'organizzazione di prova. Gli esempi servono a mostrare le regole configurate e non definiscono la politica aziendale.

| Percorso | Cosa fare | Esito da verificare |
| --- | --- | --- |
| Standard | Approva in CAB un modello con condizione `tipo_intervento: Correttivo`. Prova un correttivo e poi un evolutivo con lo stesso modello. | Il correttivo riporta il modello come fonte dell'autorizzazione. L'evolutivo fuori condizione resta bloccato. |
| Normale | Collega al change un rilascio, esamina il fascicolo, aggiungi un piano e riaprilo dalla seduta. Con quorum due, registra prima una sola presenza votante. | Le prove risultano cambiate. Sotto quorum la decisione è bloccata. Con quorum raggiunto è possibile deliberare un rinvio motivato. |
| Emergenza | Con il CAB ristretto e la ratifica fuori seduta attivi, invia in autorizzazione un change di emergenza. Fai decidere il soggetto incaricato fuori seduta e apri il CAB. | La decisione compare tra quelle da ratificare. La seduta successiva consente di registrare la ratifica. L'eventuale revisione a posteriori del CAB ordinario ha uno scopo distinto. |

Il test browser `web/e2e/cab-indipendente.spec.ts` prepara i dati in organizzazioni temporanee. I test di integrazione `TestCABIndipendente`, `TestCABEmergenzaRatifica` e `TestChangeModelloStandardECAB` verificano anche quorum, rigetto delle prove superate, approvazione e ratifica.

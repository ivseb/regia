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
- Il catalogo dei modelli standard non è in questo modulo: finché non c'è, nessun change segue un modello valido e l'autorizzazione passa dal responsabile.

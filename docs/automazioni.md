# Automazioni

Le regole dei processi fanno il lavoro ripetitivo al posto delle persone. Si leggono come una frase: «Quando… solo se… allora…». Oltre a reagire a quando un elemento nasce o cambia fase, possono:
- scattare quando cambia un campo;
- scattare qualche giorno prima o dopo una data;
- girare ogni giorno o ogni settimana.

Esempi:
- quando la priorità passa da bassa ad alta, avvisa il responsabile;
- 30 giorni prima della scadenza delle evidenze di un controllo, crea un'attività collegata per rinnovarle;
- ogni lunedì, commenta le richieste ferme in valutazione da più di due settimane.

Serve a chi configura i processi, con il permesso di amministrare i processi.

## Dove si scrivono
Menu **Processi** → apri un processo → sezione delle regole. La regola si compone scegliendo dai menu e si legge sempre come frase. Le modifiche valgono quando pubblichi la versione del processo; le regole già pubblicate non cambiano finché non pubblichi.

## Quando scatta
| Evento | Esempio |
|---|---|
| l'elemento nasce | «quando nasce una richiesta» |
| entra in una fase o ne esce | «quando entra in Approvazione» |
| cambia un campo | «quando cambia il campo Priorità» |
| qualche giorno prima o dopo una data | «mancano 30 giorni a Scadenza» |
| ogni giorno | «ogni giorno» |
| ogni settimana | «ogni lunedì» |

- **Cambio di campo:** scatta solo se il valore cambia davvero, non se viene riscritto uguale. Nella condizione puoi usare anche il valore di prima: per esempio «priorità prima: bassa» e «priorità: alta».
- **Date:** la scadenza, la data d'inizio, i campi data del tipo e le date che i moduli mettono a disposizione, come la prossima scadenza delle evidenze di un controllo.
- **Regole a tempo e periodiche:** girano una volta al giorno, una sola volta per elemento e per data. Riguardano gli elementi aperti, non in bozza e non chiusi.

## Cosa fa
| Azione | Cosa succede |
|---|---|
| Imposta un campo | a un valore, alla data di oggi più o meno qualche giorno, oppure svuota il campo |
| Manda una notifica | a un membro, a un gruppo, a chi ha un ruolo sull'elemento o a chi lo segue |
| Aggiungi un commento | sull'elemento, firmato «Automazione» se nessuno ha causato l'evento |
| Crea un elemento collegato | di un tipo scelto, con titolo e relazione; l'elemento nuovo segue il suo processo |
| Invia un webhook | a uno dei webhook già configurati dall'amministratore |

Nei testi puoi usare dei segnaposto, scelti da un menu: titolo, chiave, fase, tipo, spazio, data di oggi, link all'elemento, valore di un campo o il suo valore precedente.

Le azioni che avevano già le regole restano: assegnare un ruolo, applicare una baseline di requisiti e le altre dei moduli.

## Anteprima e controllo
- **Anteprima:** mentre scrivi una regola a tempo, l'editor dice quanti elementi la farebbero scattare nei prossimi 30 giorni, oppure al prossimo giro.
- **Ultime esecuzioni:** per le regole a tempo pubblicate vedi le ultime esecuzioni e il loro esito.
- **Storia:** ogni modifica fatta da una regola compare nella storia dell'elemento, con il nome della regola, ed è registrata nel registro di audit.

## Garanzie
- **Una volta sola:** la stessa regola non scatta due volte sullo stesso elemento per la stessa data. Se la data si sposta, scatta di nuovo sulla data nuova.
- **Niente catene infinite:** una modifica fatta da una regola può far scattare le regole di quel cambio, ma solo per un passo. Una regola non fa scattare mai sé stessa.
- **Niente recuperi del passato:** una regola nuova non scatta su date già passate. Se il server resta spento, recupera le occorrenze degli ultimi 7 giorni.
- **Errori senza blocchi:** se un'azione non si può applicare, per esempio perché un valore non è più ammesso, la storia dice «non applicata» e il motivo. La modifica di chi ha causato l'evento va avanti.
- **Permessi:** la regola agisce con l'autorità di chi ha pubblicato il processo. Le notifiche arrivano solo a chi può leggere l'elemento, e i webhook sono solo quelli configurati dall'amministratore.
- **Fuso orario:** «oggi» è il giorno nel fuso dell'organizzazione.

## Limiti di oggi
- I cambi di assegnatario, date della pianificazione e genitore non fanno scattare le regole: valgono i campi personalizzati e il titolo.
- Non c'è un'azione «cambia fase», né rami se/altrimenti o attese.
- Le regole a tempo girano al massimo 200 occorrenze ogni 15 minuti per organizzazione; il resto passa al giro dopo, senza perdere nulla.

Dettagli tecnici: [sviluppo/automazioni.md](sviluppo/automazioni.md).

# Avvisi dell'organizzazione

Questa guida è per chi è responsabile di un processo, e per chi amministra Regia. Spiega come far arrivare un avviso alle persone giuste quando una richiesta cambia fase.

Esempio: «Quando una richiesta di Demand entra in Approvazione, avvisa il gruppo PMO in app e per email.»

## A cosa serve

Il PMO non deve controllare ogni giorno l'elenco delle richieste. Basta una regola, e Regia lo avvisa quando serve.

Le regole sono tue se sei responsabile del processo. L'amministratore può sempre scriverle. Chi non è responsabile non le vede e non le cambia.

## Dove si trovano

- **Nella pagina del processo**, scheda **Avvisi**: le regole di quel processo.
- **In Configurazione → Avvisi dell'organizzazione**: tutte le regole dei processi che puoi vedere. Quelle di processi che non gestisci sono in sola lettura.

Sotto l'elenco c'è «Ultime modifiche qui»: chi ha cambiato cosa, e quando.

## Quando parte un avviso

Scegli uno di questi momenti:

- **Una richiesta entra in una fase.** Scegli la fase, per esempio Approvazione.
- **Nasce una richiesta.** L'avviso parte appena la richiesta entra nel processo.
- **Si apre un'approvazione.** Puoi scegliere una fase, oppure «Qualunque fase».

La regola vale per un solo processo. Per avvisare in due processi servono due regole.

### Solo se…

Puoi aggiungere una condizione, con lo stesso costruttore dei processi. Per esempio: solo se l'importo supera una soglia. Senza condizione l'avviso parte sempre.

## Chi riceve l'avviso

Puoi scegliere, anche più di uno:

- **un gruppo**: ricevono l'avviso tutti i suoi membri;
- **una persona**;
- **un ruolo sulla richiesta**: per esempio chi è Sponsor di quella richiesta;
- **un organo**: i membri che votano.

Regole che valgono sempre:

- Chi fa l'azione non avvisa sé stesso.
- Chi non può leggere la richiesta non riceve niente. Vale anche per le richieste riservate.
- Se una persona rientra in più regole per lo stesso evento, riceve **un solo avviso**: quello della prima regola. Le regole con l'email contano per prime.

## Dove arriva

- **In app: sempre.** Lo decide l'organizzazione.
- **Anche per email**, se vuoi. Serve che il server di Regia sia collegato alla posta. Se non lo è, la scelta è spenta e lo dice.

Puoi scrivere un **testo breve**. Compare nell'avviso, dopo il nome della richiesta. Esempio: «Da guardare entro domani».

## Cosa possono fare le persone

Le persone **non possono spegnere** questi avvisi in app. Dal loro Profilo possono solo togliere l'email.

Nelle preferenze (**Profilo → Notifiche → Per conoscenza**) la riga si legge così: «In app: sempre (lo decide l'organizzazione)». La persona sceglie solo l'email.

Chi ha silenziato tutto riceve comunque questi avvisi in app. Per questo usa le regole con giudizio: poche e utili.

## Cambiare una regola

- **Modifica** cambia fase, destinatari, canale e testo.
- **Spegni** ferma la regola senza cancellarla. **Riattiva** la fa ripartire.
- **Cancella** la toglie. Regia chiede conferma.

Ogni creazione, modifica e cancellazione resta nel registro, con i valori di prima e di dopo.

## Sul computer e sul telefono

Nella stessa pagina, in **Avvisi sui dispositivi**, chi amministra decide se gli avvisi arrivano anche a Regia chiusa e prova la rete. Leggi [Avvisi sul computer e sul telefono](device-alerts.md).

## Cosa non fa

- Non cambia il testo delle email: resta quello di sempre.
- Non avvisa chi non ha accesso alla richiesta.
- Le scadenze delle notifiche degli incidenti sono un'altra cosa: stanno in Rischi e incidenti.

# Calendario e agenda degli organi

Questa pagina spiega come un organo, per esempio la Design Authority, tiene il calendario delle sue sedute, come apre l'agenda alle prenotazioni e come chi segue un'iniziativa si prenota.

## Il calendario delle sedute

In **Organi e sedute** il calendario si guarda per **Mese**, per **Settimana** o come **Elenco**, di tutti gli organi, dei propri o di uno solo. Sul telefono c'è l'elenco.

Tutti i membri di un organo ne gestiscono il calendario:
- **Aggiungere una seduta:** clic su un giorno, o su un'ora libera della settimana. Si può ripetere ogni settimana, ogni due settimane o ogni mese nello stesso giorno, per esempio il primo martedì.
- **Spostarla:** si trascina su un altro giorno o un'altra ora. Nella settimana, tirando il bordo in basso si cambia la durata.
- **Modificarla o annullarla:** clic sulla seduta. Per annullare serve il perché.

Se la seduta fa parte di una serie si sceglie: **Solo questa seduta** oppure **Tutta la serie ancora da tenere**. Prima di confermare Regia dice quali date cadono in un giorno di festa e quante persone ricevono l'avviso. Per una serie l'avviso è uno solo.

Nelle impostazioni dell'organo, **Chi gestisce il calendario** lo può limitare a **Solo presidente e segretario**. Convocare, ordine del giorno, decisioni e verbale restano comunque a loro due.

## Le sedute in Outlook, Google o Apple

**Aggiungi a Outlook o Google** crea un indirizzo personale. Aggiunto al proprio calendario mostra le sedute degli organi in cui si siede, con ora, luogo e collegamento, e si aggiorna da solo. L'ordine del giorno non c'è. Le sedute si cambiano solo in Regia.

- L'indirizzo si legge una volta sola. Chi lo conosce vede quando e dove sono le sedute: non va condiviso. Se succede, se ne crea uno nuovo e quello di prima smette di funzionare.
- Smette di funzionare anche quando la persona non può più entrare in Regia.
- Outlook sul Web e Google leggono l'indirizzo da Internet. Se Regia si apre solo dalla rete aziendale non ci arrivano: in quel caso dalla seduta si usa **Scarica per il mio calendario**.
- Ogni quanto si aggiorna lo decide il programma di calendario, di solito entro qualche ora.

## L'agenda prenotabile

Invece di chiedere un incontro per mail:
- l'organo apre delle **finestre**, cioè sedute con dei posti;
- chi segue un progetto o una richiesta ne **prenota** una, con gli allegati;
- la prenotazione diventa un punto all'ordine del giorno della seduta;
- dopo l'incontro l'organo dichiara **entro quando darà il suo esito**, e quella data diventa una scadenza.

## Organo prenotabile

Nella scheda dell'organo si accende **Prenotabile** e si scelgono:
- la durata di un incontro;
- quanti giorni servono di solito per dare l'esito.

Le finestre si creano dal calendario come ogni altra seduta, per esempio «ogni martedì dalle 10 alle 12, fino a fine marzo», lasciando acceso **Si può prenotare** e scrivendo quante iniziative ci stanno. Se l'organo ha già una seduta in quel momento non ne nasce una seconda. Una finestra non si apre nel passato, e i posti non scendono sotto le prenotazioni già fatte.

## Prenotare

Su un progetto, una richiesta o un work package, nella scheda **Agenda degli organi**:
1. scegli una finestra libera;
2. scrivi una nota;
3. scegli gli allegati da portare, oppure ne carichi uno nuovo.

Può prenotare chi può modificare l'elemento.

La prenotazione mette l'iniziativa all'ordine del giorno della seduta. Se Regia l'aveva già iscritta da sola, perché aspettava una decisione dell'organo, la prenotazione si aggancia a quel punto e non ne crea un secondo.

Prima della seduta la prenotazione si può annullare. Se l'organo toglie il punto dalla seduta, o annulla la seduta, la prenotazione si annulla e chi l'aveva fatta riceve un avviso.

## Dopo l'incontro: la data promessa

A seduta svolta, il presidente o il segretario dell'organo dichiara entro quando darà l'esito. Regia propone la data in giorni lavorativi. Da quel momento la data:
- si vede sull'elemento;
- è in **Da fare** del presidente e del segretario;
- diventa una milestone del piano, se l'elemento è un progetto con un piano;
- è un dato che regole e cancelli possono usare: `board.outcome_due` e `board.outcome_late`.

Regia manda un sollecito il giorno prima della scadenza e il giorno dopo, se l'esito non è ancora arrivato.

Quando l'organo consegna l'esito, con una nota ed eventualmente una pagina di linee guida, la scadenza si chiude. Un esito consegnato in ritardo resta segnato come tale.

## Per chi sviluppa

- **API:**
  - `/api/v1/governance/bodies/{id}/slots`;
  - `/api/v1/governance/slots`;
  - `/api/v1/governance/meetings/{id}/bookings`, con annullamento, promessa e consegna;
  - `/api/v1/governance/bookings?element=`.
- **Calendario:** `/api/v1/governance/calendar` crea, `…/{id}/change` e `…/{id}/cancel` cambiano una seduta o la serie (`scope`); con `preview` non scrivono niente. `/api/v1/governance/calendar-feed` gestisce l'indirizzo personale, `/api/v1/calendar-feeds/{indirizzo}.ics` lo legge senza sessione.
- **Migrazioni:** 0343-0345, 0620.
- **Registro:** le azioni sono `governance.slot.*`, `governance.booking.*`, `governance.calendar.series` e `calendar_feed.*`.

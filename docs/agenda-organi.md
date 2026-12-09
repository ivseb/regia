# Agenda degli organi a prenotazione

Questa pagina spiega come un organo, per esempio la Design Authority, apre la sua agenda e come chi segue un'iniziativa si prenota.

## L'idea

Invece di chiedere un incontro per mail:
- l'organo pubblica delle **finestre**;
- chi segue un progetto o una richiesta ne **prenota** una, con gli allegati;
- la prenotazione diventa un punto all'ordine del giorno della seduta;
- dopo l'incontro l'organo dichiara **entro quando darà il suo esito**, e quella data diventa una scadenza.

## Organo prenotabile

Nella scheda dell'organo si accende **Prenotabile** e si scelgono:
- la durata di un incontro;
- quanti giorni servono di solito per dare l'esito.

Nella scheda **Finestre** si pubblicano finestre ricorrenti, per esempio «ogni martedì dalle 10 alle 12, per sei settimane, tre iniziative a volta». Ogni finestra è una seduta dell'organo, con data, luogo e link. Pubblicare due volte la stessa data non la duplica. Una finestra già passata non si pubblica.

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
- è un dato che regole e cancelli possono usare: `organo.esito_atteso` e `organo.esito_in_ritardo`.

Regia manda un sollecito il giorno prima della scadenza e il giorno dopo, se l'esito non è ancora arrivato.

Quando l'organo consegna l'esito, con una nota ed eventualmente una pagina di linee guida, la scadenza si chiude. Un esito consegnato in ritardo resta segnato come tale.

## Per chi sviluppa

- **API:**
  - `/api/v1/governance/bodies/{id}/slots`;
  - `/api/v1/governance/slots`;
  - `/api/v1/governance/meetings/{id}/bookings`, con annullamento, promessa e consegna;
  - `/api/v1/governance/bookings?element=`.
- **Migrazioni:** 0343-0345.
- **Registro:** le azioni sono `governance.slot.*` e `governance.booking.*`.

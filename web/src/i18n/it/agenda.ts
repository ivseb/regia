// Agenda prenotabile degli organi: finestre, prenotazioni, data promessa dell'esito.
// Pagine: web/src/pages/agenda/. Server: internal/modules/governance/booking.go e slots.go.
import type { Source } from "../types";

export default {
  "agenda.allegati": "Allegati scelti per la seduta",
  "agenda.delivered": "Esito consegnato",
  "agenda.deliveredLate": "Esito consegnato in ritardo (promesso per il {date})",
  "agenda.overdue": "In ritardo: era atteso per il {date}",
  "agenda.within": "Entro il {date}",
  "agenda.indietro": "Indietro",
  "agenda.annulla": "Annulla la prenotazione",
  "agenda.cancelConfirm": "Annullare la prenotazione? Il punto esce dall'ordine del giorno.",
  "agenda.ourNote": "Nota di chi ha prenotato: {note}",

  "agenda.organo.bookable": "Prenotabile",
  "agenda.organo.bookableHelp":
    "L'organo pubblica delle finestre e chi porta un progetto o una richiesta ne prenota una. La prenotazione mette il punto all'ordine del giorno.",
  "agenda.organo.minuti": "Minuti per iniziativa",
  "agenda.organo.giorni": "Giorni per l'esito",
  "agenda.organo.daysHelp":
    "Dopo la seduta Regia propone questa data, in giorni lavorativi, per l'esito promesso. L'organo la può cambiare.",

  "agenda.finestre.seats": "{free} posti liberi su {capacity}",
  "agenda.finestre.fall": { one: "Cade {count} prenotazione.", other: "Cadono {count} prenotazioni." },

  "agenda.elemento.titolo": "Agenda degli organi",
  "agenda.elemento.aiuto":
    "Prenota la finestra di un organo per portare qui l'iniziativa: il punto entra all'ordine del giorno con la tua nota e gli allegati. Dopo la seduta l'organo dice entro quando darà l'esito.",
  "agenda.elemento.book": "Prenota {body}",
  "agenda.elemento.noBody": "Nessun organo ha un'agenda prenotabile.",
  "agenda.elemento.bookings": "Prenotazioni",
  "agenda.elemento.nessuna": "Nessuna prenotazione per questa iniziativa.",
  "agenda.percorso.book": "Prenota la prossima finestra di {body}",
  "agenda.percorso.freeOnes": "Date libere: {dates}",
  "agenda.elemento.sedute": "Sedute prenotate",
  "agenda.porta.titolo": "Porta a un comitato",
  "agenda.porta.organo": "Organo",
  "agenda.porta.fatto": "Prenotato: la prenotazione e l'esito promesso si vedono in «Avanzamento».",
  "agenda.porta.vedi": "Vedi la prenotazione",
  "agenda.porta.altro": "Porta a un comitato…",
  "agenda.porta.menuHint": "Prenoti tu una finestra libera: il punto entra subito all'ordine del giorno.",

  "agenda.book.titolo": "Prenota {body}",
  "agenda.book.finestra": "Finestra",
  "agenda.book.noneFree": "Nessuna finestra libera: l'organo deve pubblicarne di nuove.",
  "agenda.book.minuti": "{minutes} minuti per iniziativa",
  "agenda.book.nota": "Nota per l'organo",
  "agenda.book.noteExample": "Che cosa chiedi all'organo, per esempio il parere sull'architettura",
  "agenda.book.allegati": "Allegati",
  "agenda.book.attachmentsHelp":
    "Scegli quali allegati dell'iniziativa mettere a disposizione della seduta, oppure carica un file nuovo.",
  "agenda.book.noAttachment": "L'iniziativa non ha ancora allegati.",
  "agenda.book.carica": "Carica un allegato",
  "agenda.book.caricamento": "Caricamento in corso…",
  "agenda.book.conferma": "Prenota la finestra",

  "agenda.stato.booked": "Prenotata",
  "agenda.stato.held": "Seduta svolta",
  "agenda.stato.cancelled": "Annullata",

  "agenda.esito.atteso": "Linee guida di {body} attese entro il {date}",
  "agenda.esito.deliveredBy": "Esito consegnato da {body}",
  "agenda.esito.milestone": "Nel piano: {key}",
  "agenda.esito.notPromised": "{body} non ha ancora detto entro quando darà l'esito.",

  "agenda.seduta.titolo": "Prenotazioni",
  "agenda.seduta.seats": "{booked} di {capacity} posti",
  "agenda.seduta.nessuna": "Nessuna prenotazione per questa finestra.",
  "agenda.seduta.annullate": { one: "Prenotazione annullata: {keys}", other: "{count} prenotazioni annullate: {keys}" },
  "agenda.seduta.bookedBy": "Prenotato da {name}",
  "agenda.seduta.automatically": "Stai agendo d'ufficio al posto di {who}: serve una motivazione.",
  "agenda.seduta.promiseWithin": "Esito promesso entro il",
  "agenda.seduta.changeDate": "Cambia la data promessa",
  "agenda.seduta.promise": "Prometti la data",
  "agenda.seduta.updateDate": "Aggiorna la data",
  "agenda.seduta.proposta": "Proposta di Regia: {days} giorni lavorativi dopo la seduta, il {date}.",
  "agenda.seduta.promisedNote": "Nota (facoltativa)",
  "agenda.seduta.motivazione": "Motivazione",
  "agenda.seduta.outcomeReason": "Motivazione ed esito",
  "agenda.seduta.esito": "Esito o linee guida",
  "agenda.seduta.outcomeExample": "Che cosa ha deciso l'organo e dove si legge",
  "agenda.seduta.delivery": "Consegna l'esito",
  "agenda.seduta.deliveryOpen": "Consegna l'esito",

  "agenda.dafare.titolo": "Agenda degli organi",
  "agenda.dafare.aiuto": "Le date da promettere dopo una seduta e gli esiti promessi da consegnare.",
  "agenda.dafare.promise": "Di' entro quando darai l'esito: {body}",
  "agenda.dafare.delivery": "Consegna l'esito: {body}",
  "agenda.dafare.open": "Apri la seduta",

  "agenda.storia.book": "ha prenotato la finestra del {when} di {body}",
  "agenda.storia.cancel": "ha annullato la prenotazione della finestra del {when} di {body}",
  "agenda.storia.removed":
    "Il punto è stato tolto dall'ordine del giorno di {body} del {when}: la prenotazione è annullata",
  "agenda.storia.promise": "{body} ha promesso l'esito entro il {date}",
  "agenda.storia.deliver": "{body} ha consegnato l'esito",
  "agenda.storia.deliverLate": "{body} ha consegnato l'esito in ritardo",
} satisfies Source;

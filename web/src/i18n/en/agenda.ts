// Traduzione inglese di it/agenda.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/agenda";

export default {
  "agenda.allegati": "Attachments chosen for the meeting",
  "agenda.delivered": "Outcome delivered",
  "agenda.deliveredLate": "Outcome delivered late (promised for {date})",
  "agenda.overdue": "Late: it was due on {date}",
  "agenda.within": "By {date}",
  "agenda.indietro": "Back",
  "agenda.annulla": "Cancel the booking",
  "agenda.cancelConfirm": "Cancel the booking? The item leaves the agenda.",
  "agenda.ourNote": "Note from whoever booked: {note}",

  "agenda.organo.bookable": "Bookable",
  "agenda.organo.bookableHelp":
    "The body publishes windows and whoever brings a project or a request books one. Booking puts the item on the agenda.",
  "agenda.organo.minuti": "Minutes per item",
  "agenda.organo.giorni": "Days for the outcome",
  "agenda.organo.daysHelp":
    "After the meeting Regia proposes this date, in working days, for the promised outcome. The body can change it.",

  "agenda.finestre.seats": "{free} free places out of {capacity}",
  "agenda.finestre.fall": { one: "{count} booking falls.", other: "{count} bookings fall." },

  "agenda.elemento.titolo": "Body agendas",
  "agenda.elemento.aiuto":
    "Book a body's window to bring this item to it: the item joins the agenda with your note and attachments. After the meeting the body says when it will give the outcome.",
  "agenda.elemento.book": "Book {body}",
  "agenda.elemento.noBody": "No body has a bookable agenda.",
  "agenda.elemento.bookings": "Bookings",
  "agenda.elemento.nessuna": "No bookings for this item.",
  "agenda.percorso.book": "Book the next window of {body}",
  "agenda.percorso.freeOnes": "Free dates: {dates}",
  "agenda.elemento.sedute": "Booked meetings",
  "agenda.porta.titolo": "Take it to a committee",
  "agenda.porta.organo": "Body",
  "agenda.porta.fatto": "Booked: the booking and the promised outcome are shown in “Progress”.",
  "agenda.porta.vedi": "See the booking",
  "agenda.porta.altro": "Take it to a committee…",
  "agenda.porta.menuHint": "You book a free window yourself: the item goes straight onto the agenda.",

  "agenda.book.titolo": "Book {body}",
  "agenda.book.finestra": "Window",
  "agenda.book.noneFree": "No free window: the body has to publish new ones.",
  "agenda.book.minuti": "{minutes} minutes per item",
  "agenda.book.nota": "Note for the body",
  "agenda.book.noteExample": "What you are asking the body, for example an opinion on the architecture",
  "agenda.book.allegati": "Attachments",
  "agenda.book.attachmentsHelp":
    "Choose which of the item's attachments to make available to the meeting, or upload a new file.",
  "agenda.book.noAttachment": "The item has no attachments yet.",
  "agenda.book.carica": "Upload an attachment",
  "agenda.book.caricamento": "Uploading…",
  "agenda.book.conferma": "Book the window",

  "agenda.stato.booked": "Booked",
  "agenda.stato.held": "Meeting held",
  "agenda.stato.cancelled": "Cancelled",

  "agenda.esito.atteso": "Guidelines from {body} due by {date}",
  "agenda.esito.deliveredBy": "Outcome delivered by {body}",
  "agenda.esito.milestone": "In the plan: {key}",
  "agenda.esito.notPromised": "{body} has not said yet when it will give the outcome.",

  "agenda.seduta.titolo": "Bookings",
  "agenda.seduta.seats": "{booked} of {capacity} places",
  "agenda.seduta.nessuna": "No bookings for this window.",
  "agenda.seduta.annullate": { one: "Cancelled booking: {keys}", other: "{count} cancelled bookings: {keys}" },
  "agenda.seduta.bookedBy": "Booked by {name}",
  "agenda.seduta.automatically": "You are acting ex officio in place of {who}: a reason is required.",
  "agenda.seduta.promiseWithin": "Outcome promised by",
  "agenda.seduta.changeDate": "Change the promised date",
  "agenda.seduta.promise": "Promise the date",
  "agenda.seduta.updateDate": "Update the date",
  "agenda.seduta.proposta": "Regia suggests {days} working days after the meeting: {date}.",
  "agenda.seduta.promisedNote": "Note (optional)",
  "agenda.seduta.motivazione": "Reason",
  "agenda.seduta.outcomeReason": "Reason and outcome",
  "agenda.seduta.esito": "Outcome or guidelines",
  "agenda.seduta.outcomeExample": "What the body decided and where to read it",
  "agenda.seduta.delivery": "Deliver the outcome",
  "agenda.seduta.deliveryOpen": "Deliver the outcome",

  "agenda.dafare.titolo": "Body agendas",
  "agenda.dafare.aiuto": "The dates to promise after a meeting and the promised outcomes to deliver.",
  "agenda.dafare.promise": "Say when you will give the outcome: {body}",
  "agenda.dafare.delivery": "Deliver the outcome: {body}",
  "agenda.dafare.open": "Open the meeting",

  "agenda.storia.book": "booked the {when} window of {body}",
  "agenda.storia.cancel": "cancelled the booking of the {when} window of {body}",
  "agenda.storia.removed": "The item was removed from the agenda of {body} on {when}: the booking is cancelled",
  "agenda.storia.promise": "{body} promised the outcome by {date}",
  "agenda.storia.deliver": "{body} delivered the outcome",
  "agenda.storia.deliverLate": "{body} delivered the outcome late",
} satisfies Translation<typeof it>;

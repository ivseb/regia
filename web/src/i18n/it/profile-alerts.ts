// Profilo: avvisi del sistema su questo dispositivo.
import type { Source } from "../types";

export default {
  "profile.alerts.title": "Avvisi su questo dispositivo.",
  "profile.alerts.offClosed":
    "Compaiono come quelli delle altre applicazioni, anche quando Regia è chiusa. Dicono che cosa ti aspetta, mai su quale richiesta.",
  "profile.alerts.offOpen":
    "Compaiono come quelli delle altre applicazioni mentre Regia è aperta, anche se stai facendo altro. Dicono che cosa ti aspetta, mai su quale richiesta.",
  "profile.alerts.activate": "Attiva su questo dispositivo",
  "profile.alerts.denied":
    "Il browser blocca gli avvisi di Regia. Consentili nelle impostazioni del sito, accanto all'indirizzo, e ricarica la pagina.",
  "profile.alerts.ios": "Su iPhone e iPad prima installa Regia, poi aprila dalla sua icona e torna qui.",
  "profile.alerts.on": "Avvisi attivi: {device}.",
  "profile.alerts.connecting": "Sto collegando questo dispositivo…",
  "profile.alerts.onClosed": "Arrivano anche quando Regia è chiusa.",
  "profile.alerts.onOpen": "Arrivano finché Regia è aperta, anche ridotta a icona o in un'altra scheda.",
  "profile.alerts.onFailed":
    "Per ora arrivano solo con Regia aperta: questo browser non ha ancora raggiunto il servizio che li consegna. La prima volta può volerci un minuto; se resta così, può dipendere dalla rete.",
  "profile.alerts.device": "{browser} su {system}",
  "profile.alerts.test": "Prova",
  "profile.alerts.testBody": "Funziona: gli avvisi di Regia arrivano su questo dispositivo.",
  "profile.alerts.stop": "Spegni qui",
  "profile.alerts.outcome.ok":
    "Avviso inviato. Se non lo vedi, controlla che il computer o il telefono consenta gli avvisi del browser.",
  "profile.alerts.outcome.gone": "Questo dispositivo non riceve più gli avvisi. Spegnili e attivali di nuovo.",
  "profile.alerts.outcome.refused": "Il servizio del browser ha rifiutato l'avviso. Avvisa chi amministra Regia.",
  "profile.alerts.outcome.unreachable":
    "Il server di Regia non raggiunge il servizio di questo browser. Avvisa chi amministra Regia: può essere il firewall.",
  "profile.alerts.others": "Altri dispositivi",
  "profile.alerts.unnamed": "Un altro browser",
  "profile.alerts.since": "Attivo dal {date}",
  "profile.alerts.failing": "Attivo dal {date}, ma l'ultimo avviso non è partito",
  "profile.alerts.remove": "Togli",
  "profile.alerts.removeNamed": "Togli {name}",
} satisfies Source;

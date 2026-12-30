// Testi dei gruppi di chiavi «risks.detail.», «risks.report.», «risks.page.».
import type { Source } from "../types";

export default {
  // Rischio: il passo successivo nella scheda Dettagli.
  "risks.detail.next": "Prossimo passo",
  "risks.detail.next.inerente":
    "Valuta probabilità e impatto inerenti sulla matrice: senza, il rischio non passa a «Valutato».",
  "risks.detail.next.trattamento":
    "Scegli il trattamento: mitigare, trasferire o evitare con piano e scadenza (poi «Avvia il trattamento»), oppure accettare con il rischio residuo valutato (poi «Chiedi l'accettazione»).",
  "risks.detail.next.piano": "Per avviare il trattamento servono il piano e la sua scadenza.",
  "risks.detail.next.residuo":
    "Valuta il rischio residuo: serve per chiedere l'accettazione e per chiudere il trattamento.",

  "risks.detail.notAssessed": "Rischio non ancora valutato.",
  "risks.detail.openPostmortem": "Postmortem e azioni correttive",
  // Rischio segnalato: chi lo prende in carico.
  "risks.report.fatto": "Hai segnalato il rischio {key}.",
  "risks.report.chi":
    "Lo prende in carico {who}: lo valuta sulla matrice, sceglie il titolare e il trattamento. Ti arrivano gli aggiornamenti nella scheda del rischio.",
  "risks.report.chiRiskManager":
    "Lo prende in carico il risk manager: lo valuta sulla matrice, sceglie il titolare e il trattamento. Ti arrivano gli aggiornamenti nella scheda del rischio.",
  "risks.report.open": "Apri {key}",
  "risks.report.altro": "Segnala un altro rischio",
  "risks.report.close": "Chiudi",

  // rischi
  "risks.page.report": "Segnala un rischio",
  "risks.page.send": "Segnala il rischio",
  "risks.page.nota": "Titolare, rischio residuo e trattamento li decide il risk manager.",
} satisfies Source;

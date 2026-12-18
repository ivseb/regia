// Verifica per compiti, seconda ondata (gruppo A): rischi, comitati, privacy, conformità e
// spazio dell'auditor. Ogni schermata dice dove si fa il passo successivo.
import type { Source } from "../types";

export default {
  // Il rimedio di un controllo del ciclo del rischio (internal/engine/rimedio.go, risk_assessment).
  "ondata2.a.rimedio.riskAssessment": "Apri «Valuta e tratta»",

  // Pannello «Campi» vuoto: i dati veri stanno in una scheda.
  "ondata2.a.campi.altrove.risk":
    "Il rischio non ha campi aggiuntivi: valutazione sulla matrice, trattamento, piano e titolare stanno nella scheda «{tab}», in «Valuta e tratta».",
  "ondata2.a.campi.altrove.incident":
    "L'incidente non ha campi aggiuntivi: impatti, classificazione, notifiche e cronologia stanno nella scheda «{tab}».",
  "ondata2.a.campi.altrove.ict_provider":
    "Il fornitore non ha campi aggiuntivi: dati, contratti e applicazioni servite stanno nella scheda «{tab}».",
  "ondata2.a.campi.altrove.control":
    "Il controllo non ha campi aggiuntivi: requisiti coperti, efficacia ed evidenze stanno nella scheda «{tab}».",
  "ondata2.a.campi.altrove.evidence":
    "L'evidenza non ha campi aggiuntivi: controlli, validità e convalida stanno nella scheda «{tab}».",
  "ondata2.a.campi.altrove.bia":
    "La BIA non ha campi aggiuntivi: la griglia degli impatti, RTO e RPO stanno nella scheda «{tab}».",
  "ondata2.a.campi.altrove.resilience_test":
    "La prova non ha campi aggiuntivi: scenario, esito e rilievi stanno nella scheda «{tab}».",
  "ondata2.a.campi.altrove.apri": "Apri «{tab}»",

  // Rischio: il passo successivo nella scheda Dettagli.
  "ondata2.a.rischio.prossimo": "Prossimo passo",
  "ondata2.a.rischio.prossimo.inerente":
    "Valuta probabilità e impatto inerenti sulla matrice: senza, il rischio non passa a «Valutato».",
  "ondata2.a.rischio.prossimo.trattamento":
    "Scegli il trattamento: mitigare, trasferire o evitare con piano e scadenza (poi «Avvia il trattamento»), oppure accettare con il rischio residuo valutato (poi «Chiedi l'accettazione»).",
  "ondata2.a.rischio.prossimo.piano": "Per avviare il trattamento servono il piano e la sua scadenza.",
  "ondata2.a.rischio.prossimo.residuo":
    "Valuta il rischio residuo: serve per chiedere l'accettazione e per chiudere il trattamento.",

  // Rischio segnalato: chi lo prende in carico.
  "ondata2.a.segnala.fatto": "Hai segnalato il rischio {key}.",
  "ondata2.a.segnala.chi":
    "Lo prende in carico {who}: lo valuta sulla matrice, sceglie il titolare e il trattamento. Ti arrivano gli aggiornamenti nella scheda del rischio.",
  "ondata2.a.segnala.chiRiskManager":
    "Lo prende in carico il risk manager: lo valuta sulla matrice, sceglie il titolare e il trattamento. Ti arrivano gli aggiornamenti nella scheda del rischio.",
  "ondata2.a.segnala.apri": "Apri {key}",
  "ondata2.a.segnala.altro": "Segnala un altro rischio",
  "ondata2.a.segnala.chiudi": "Chiudi",

  // Seduta: la decisione che non sposta la richiesta, detta prima del clic.
  "ondata2.a.seduta.nonSposta": "Questa decisione resta agli atti della seduta e non sposta la richiesta.",
  "ondata2.a.seduta.serve": "Per farla avanzare serve l'approvazione «{stage}», che decide {who}.",
  "ondata2.a.seduta.serveSenzaNomi":
    "Per farla avanzare serve l'approvazione «{stage}», che ancora non ha approvatori: chiedi a chi configura le approvazioni.",
  "ondata2.a.seduta.nessunaAperta":
    "Sulla richiesta non c'è un'approvazione aperta: la fa avanzare chi la segue, dalla sua scheda.",
  "ondata2.a.seduta.apriRichiesta": "Apri {key}",
  "ondata2.a.seduta.dopo": "La decisione è agli atti: la richiesta resta in «{state}».",
  // Inizio della seduta: chi la inizia è presente, e la data diversa da oggi si dice.
  "ondata2.a.seduta.presente": "Risulterai presente; gli altri presenti li segni nelle presenze.",
  "ondata2.a.seduta.fuoriData": "La seduta è prevista per {date}, non oggi. Se la inizi adesso risulta svolta oggi.",
  "ondata2.a.seduta.iniziaComunque": "Inizia lo stesso",

  // Vista di crisi: anche la notifica al Garante (GDPR) nell'orologio.
  "ondata2.a.crisi.gdpr": "GDPR · Notifica al Garante",
  "ondata2.a.crisi.gdprScaduta":
    "Il termine di 72 ore è passato: la notifica va inviata subito, con i motivi del ritardo.",
  "ondata2.a.crisi.gdprChi": "La invia il DPO: {dpos}.",
  "ondata2.a.crisi.gdprApri": "Apri la Vista DPO",

  // Vista DPO: segnalare una violazione.
  "ondata2.a.violazione.segnala": "Segnala una violazione",
  "ondata2.a.violazione.aiuto":
    "Si apre un incidente già segnato come violazione di dati personali: il termine di 72 ore parte dalla rilevazione.",
  "ondata2.a.violazione.nota": "Dati personali coinvolti",
  "ondata2.a.violazione.notaEsempio": "Es. indirizzi email e numeri di telefono di circa 2.000 clienti",
  "ondata2.a.violazione.registra": "Registra la violazione",
  "ondata2.a.violazione.fatto": "Violazione registrata sull'incidente {key}.",
  "ondata2.a.violazione.chiApre":
    "Una violazione si registra su un incidente, e gli incidenti li apre l'incident manager: {who}. Scrivigli cosa è successo e quando l'avete scoperto: appena lo apre la violazione compare qui.",
  "ondata2.a.violazione.chiApreNessuno":
    "Una violazione si registra su un incidente, ma nessuno ha il ruolo di incident manager: chiedi all'amministratore di assegnarlo.",

  // Requisito senza controlli: collegarne uno o crearlo da qui.
  "ondata2.a.req.nessuno": "Nessun controllo collegato.",
  "ondata2.a.req.nessunoChi": "Nessun controllo collegato: lo collega chi gestisce la conformità.",
  "ondata2.a.req.gruppo": "Questa voce raggruppa altre voci: i controlli si collegano alle voci sotto.",
  "ondata2.a.req.collega": "Collega un controllo esistente",
  "ondata2.a.req.scegli": "Scegli un controllo",
  "ondata2.a.req.collegaOk": "Collega",
  "ondata2.a.req.nuovo": "Nuovo controllo per questo requisito",
  "ondata2.a.req.nuovoTitolo": "Titolo del controllo",
  "ondata2.a.req.nuovoEsempio": "Es. Riesame annuale del quadro di gestione del rischio ICT",
  "ondata2.a.req.crea": "Crea il controllo",
  "ondata2.a.req.annulla": "Annulla",

  // Briciole di pane.
  "ondata2.a.crumb.auditSpace": "spazio dell'auditor",
} satisfies Source;

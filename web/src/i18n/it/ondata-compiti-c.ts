// Verifica per compiti, tema «Portale e progetti»: la bozza da riprendere o una richiesta nuova, il progetto nato
// dalla richiesta, chi deve accettare il work package, il lavoro finito da chiudere, «Chiedi un aggiornamento»
// al PM e la riga «In arrivo» sulla board. Le chiavi iniziano con «ondata.compiti.c.»; i messaggi d'errore stanno in errors-ondata-compiti-c.ts.
import type { Source } from "../types";

export default {
  // Portale: con una bozza aperta della stessa voce.
  "ondata.compiti.c.portal.chooseTitle": {
    one: "Hai già una richiesta di questo tipo in bozza",
    other: "Hai già {count} richieste di questo tipo in bozza",
  },
  "ondata.compiti.c.portal.chooseIntro":
    "Puoi riprendere da dove avevi lasciato, oppure iniziare una richiesta nuova: la bozza resta com'è e la ritrovi nel portale.",
  "ondata.compiti.c.portal.resumeNamed": "Riprendi «{title}»",
  "ondata.compiti.c.portal.resume": "Riprendi",
  "ondata.compiti.c.portal.startNew": "Inizia una richiesta nuova",

  // Sintesi della richiesta approvata.
  "ondata.compiti.c.request.born": "È nato il progetto {key}",
  "ondata.compiti.c.request.openProject": "Apri il progetto",

  // Work package proposto, in attesa del responsabile.
  "ondata.compiti.c.wp.awaitingWhoTeam": "In attesa che {who} (team {team}) accetti",
  "ondata.compiti.c.wp.awaitingWho": "In attesa che {who} accetti",
  "ondata.compiti.c.wp.awaitingTeam": "In attesa che il team {team} accetti",
  "ondata.compiti.c.wp.awaitingAnyone": "In attesa che il responsabile accetti",
  "ondata.compiti.c.wp.awaitingHint": "Finché non lo accetta, il work package resta «{state}».",
  "ondata.compiti.c.wp.awaitingEpic": "Quando lo accetta nasce l'epic sulla board del team.",
  "ondata.compiti.c.wp.epicAtAcceptance": "L'epic nasce sulla board del team quando il work package è accettato.",

  // Lavoro finito: chiudere l'epic e completare il work package.
  "ondata.compiti.c.epic.allClosed": "Tutte le story sono chiuse ({done} di {total})",
  "ondata.compiti.c.epic.closeHint": "Il lavoro dell'epic è finito: chiudila.",
  "ondata.compiti.c.epic.thenWp": "Poi completa il work package {key}.",
  "ondata.compiti.c.epic.close": "Chiudi l'epic",
  "ondata.compiti.c.epic.notYours": "La chiude chi lavora sulla board del team.",
  "ondata.compiti.c.epic.closedWp": "L'epic è chiusa: completa il work package {key}",
  "ondata.compiti.c.epic.openWp": "Apri il work package",
  "ondata.compiti.c.wp.storiesClosed": "Tutte le story sono chiuse",
  "ondata.compiti.c.wp.epicsFirst": "Chiudi l'epic sulla board del team, poi completa il work package.",
  "ondata.compiti.c.wp.closeEpic": "Chiudi l'epic {key}",
  "ondata.compiti.c.wp.done": "Il lavoro è finito",
  "ondata.compiti.c.wp.doneEpics": "Le epic sono chiuse: completa il work package.",
  "ondata.compiti.c.wp.doneProgress": "L'avanzamento è al 100 %: completa il work package.",
  "ondata.compiti.c.wp.complete": "Completa il work package",
  "ondata.compiti.c.wp.notYours": "Lo completa il PM o il referente del team.",
  "ondata.compiti.c.done.cannot": "Il processo non permette di chiuderlo da qui: usa i passaggi in testa alla pagina.",

  // Status report: chiedere un aggiornamento al PM.
  "ondata.compiti.c.report.ask": "Chiedi un aggiornamento a {names}",
  "ondata.compiti.c.report.askHint": "Ricevono un avviso e lo trovano nel loro «Da fare»: il report lo scrivono loro.",
  "ondata.compiti.c.report.note": "Nota per il PM (facoltativa)",
  "ondata.compiti.c.report.notePlaceholder": "Per esempio: serve per il comitato di giovedì",
  "ondata.compiti.c.report.send": "Manda l'avviso a {names}",
  "ondata.compiti.c.report.sending": "Invio…",
  "ondata.compiti.c.report.cancel": "Annulla",
  "ondata.compiti.c.report.sent": "Avviso mandato a {names}.",
  "ondata.compiti.c.report.noneSentProject": "Nessuno status report inviato per questo progetto.",
  "ondata.compiti.c.report.notify": "{actor} ti chiede di aggiornare lo status report di {key}{quote}",

  // Board del team.
  "ondata.compiti.c.board.incoming": {
    one: "In arrivo: 1 {name} da accettare",
    other: "In arrivo: {count} {name} da accettare",
  },
  "ondata.compiti.c.board.openOne": "Apri {key}",
  "ondata.compiti.c.board.openAll": "Vedili nel backlog",
} satisfies Source;

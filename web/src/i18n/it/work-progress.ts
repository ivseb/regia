// Testi dei gruppi di chiavi «work.backlogEmpty.», «work.boardEmpty.», «work.backlogEpics.», «work.done.».
import type { Source } from "../types";

export default {
  // Backlog e sprint
  "work.backlogEmpty.avvioBloccato":
    "Non si può avviare: nello spazio c'è già lo sprint attivo «{sprint}». Chiudilo prima.",

  // Board
  "work.boardEmpty.annulla": "Annulla",
  "work.boardEmpty.annullato": "{key} è tornata in «{phase}».",
  "work.boardEmpty.nonAnnullato": "{key} non è tornata indietro: {reason}",

  // Backlog.
  "work.backlogEpics.emptyEpics": "Epic senza story",
  "work.backlogEpics.emptyEpicsHint":
    "Gli epic non stanno negli sprint: apri l'epic e aggiungi le story, che poi pianifichi qui.",
  "work.backlogEpics.addStoriesTo": "Aggiungi le story a {key}",

  // Work package proposto, in attesa del responsabile.
  "work.done.wp.awaitingWhoTeam": "In attesa che {who} (team {team}) accetti",
  "work.done.wp.awaitingWho": "In attesa che {who} accetti",
  "work.done.wp.awaitingTeam": "In attesa che il team {team} accetti",
  "work.done.wp.awaitingAnyone": "In attesa che il responsabile accetti",
  "work.done.wp.awaitingHint": "Finché non lo accetta, il work package resta «{state}».",
  "work.done.wp.awaitingEpic": "Quando lo accetta nasce l'epic sulla board del team.",
  "work.done.wp.epicAtAcceptance": "L'epic nasce sulla board del team quando il work package è accettato.",

  // Lavoro finito: chiudere l'epic e completare il work package.
  "work.done.epic.allClosed": "Tutte le story sono chiuse ({done} di {total})",
  "work.done.epic.closeHint": "Il lavoro dell'epic è finito: chiudila.",
  "work.done.epic.thenWp": "Poi completa il work package {key}.",
  "work.done.epic.close": "Chiudi l'epic",
  "work.done.epic.notYours": "La chiude chi lavora sulla board del team.",
  "work.done.epic.closedWp": "L'epic è chiusa: completa il work package {key}",
  "work.done.epic.openWp": "Apri il work package",
  "work.done.wp.storiesClosed": "Tutte le story sono chiuse",
  "work.done.wp.epicsFirst": "Chiudi l'epic sulla board del team, poi completa il work package.",
  "work.done.wp.closeEpic": "Chiudi l'epic {key}",
  "work.done.wp.done": "Il lavoro è finito",
  "work.done.wp.doneEpics": "Le epic sono chiuse: completa il work package.",
  "work.done.wp.doneProgress": "L'avanzamento è al 100 %: completa il work package.",
  "work.done.wp.complete": "Completa il work package",
  "work.done.wp.notYours": "Lo completa il PM o il referente del team.",
  "work.done.done.cannot": "Il processo non permette di chiuderlo da qui: usa i passaggi in testa alla pagina.",
} satisfies Source;

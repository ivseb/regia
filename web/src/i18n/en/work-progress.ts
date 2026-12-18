// Traduzione inglese di it/work-progress.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/work-progress";

export default {
  "work.backlogEmpty.avvioBloccato": "Can't start: the space already has an active sprint, “{sprint}”. Close it first.",

  "work.boardEmpty.annulla": "Undo",
  "work.boardEmpty.annullato": "{key} is back in “{phase}”.",
  "work.boardEmpty.nonAnnullato": "{key} did not go back: {reason}",

  "work.backlogEpics.emptyEpics": "Epics without stories",
  "work.backlogEpics.emptyEpicsHint":
    "Epics are not planned in sprints: open the epic and add the stories, then plan them here.",
  "work.backlogEpics.addStoriesTo": "Add stories to {key}",

  "work.done.wp.awaitingWhoTeam": "Waiting for {who} (team {team}) to accept",
  "work.done.wp.awaitingWho": "Waiting for {who} to accept",
  "work.done.wp.awaitingTeam": "Waiting for team {team} to accept",
  "work.done.wp.awaitingAnyone": "Waiting for the owner to accept",
  "work.done.wp.awaitingHint": "Until it is accepted, the work package stays “{state}”.",
  "work.done.wp.awaitingEpic": "Once it is accepted, the epic is created on the team's board.",
  "work.done.wp.epicAtAcceptance": "The epic is created on the team's board when the work package is accepted.",

  "work.done.epic.allClosed": "All stories are closed ({done} of {total})",
  "work.done.epic.closeHint": "The epic's work is done: close it.",
  "work.done.epic.thenWp": "Then complete work package {key}.",
  "work.done.epic.close": "Close the epic",
  "work.done.epic.notYours": "Whoever works on the team's board closes it.",
  "work.done.epic.closedWp": "The epic is closed: complete work package {key}",
  "work.done.epic.openWp": "Open the work package",
  "work.done.wp.storiesClosed": "All stories are closed",
  "work.done.wp.epicsFirst": "Close the epic on the team's board, then complete the work package.",
  "work.done.wp.closeEpic": "Close epic {key}",
  "work.done.wp.done": "The work is done",
  "work.done.wp.doneEpics": "The epics are closed: complete the work package.",
  "work.done.wp.doneProgress": "Progress is at 100%: complete the work package.",
  "work.done.wp.complete": "Complete the work package",
  "work.done.wp.notYours": "The PM or the team lead completes it.",
  "work.done.done.cannot": "The process does not allow closing it from here: use the steps at the top of the page.",
} satisfies Translation<typeof it>;

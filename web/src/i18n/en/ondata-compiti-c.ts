import type { Translation } from "../types";
import type it from "../it/ondata-compiti-c";

export default {
  "ondata.compiti.c.portal.chooseTitle": {
    one: "You already have a draft request of this kind",
    other: "You already have {count} draft requests of this kind",
  },
  "ondata.compiti.c.portal.chooseIntro":
    "You can pick up where you left off, or start a new request: the draft stays as it is and you will find it in the portal.",
  "ondata.compiti.c.portal.resumeNamed": "Resume “{title}”",
  "ondata.compiti.c.portal.resume": "Resume",
  "ondata.compiti.c.portal.startNew": "Start a new request",

  "ondata.compiti.c.request.born": "Project {key} was created from this request",
  "ondata.compiti.c.request.openProject": "Open the project",

  "ondata.compiti.c.wp.awaitingWhoTeam": "Waiting for {who} (team {team}) to accept",
  "ondata.compiti.c.wp.awaitingWho": "Waiting for {who} to accept",
  "ondata.compiti.c.wp.awaitingTeam": "Waiting for team {team} to accept",
  "ondata.compiti.c.wp.awaitingAnyone": "Waiting for the owner to accept",
  "ondata.compiti.c.wp.awaitingHint": "Until it is accepted, the work package stays “{state}”.",
  "ondata.compiti.c.wp.awaitingEpic": "Once it is accepted, the epic is created on the team's board.",
  "ondata.compiti.c.wp.epicAtAcceptance": "The epic is created on the team's board when the work package is accepted.",

  "ondata.compiti.c.epic.allClosed": "All stories are closed ({done} of {total})",
  "ondata.compiti.c.epic.closeHint": "The epic's work is done: close it.",
  "ondata.compiti.c.epic.thenWp": "Then complete work package {key}.",
  "ondata.compiti.c.epic.close": "Close the epic",
  "ondata.compiti.c.epic.notYours": "Whoever works on the team's board closes it.",
  "ondata.compiti.c.epic.closedWp": "The epic is closed: complete work package {key}",
  "ondata.compiti.c.epic.openWp": "Open the work package",
  "ondata.compiti.c.wp.storiesClosed": "All stories are closed",
  "ondata.compiti.c.wp.epicsFirst": "Close the epic on the team's board, then complete the work package.",
  "ondata.compiti.c.wp.closeEpic": "Close epic {key}",
  "ondata.compiti.c.wp.done": "The work is done",
  "ondata.compiti.c.wp.doneEpics": "The epics are closed: complete the work package.",
  "ondata.compiti.c.wp.doneProgress": "Progress is at 100%: complete the work package.",
  "ondata.compiti.c.wp.complete": "Complete the work package",
  "ondata.compiti.c.wp.notYours": "The PM or the team lead completes it.",
  "ondata.compiti.c.done.cannot":
    "The process does not allow closing it from here: use the steps at the top of the page.",

  "ondata.compiti.c.report.ask": "Ask {names} for an update",
  "ondata.compiti.c.report.askHint": "They get a notice and find it in their To do: they write the report.",
  "ondata.compiti.c.report.note": "Note for the PM (optional)",
  "ondata.compiti.c.report.notePlaceholder": "For example: needed for Thursday's committee",
  "ondata.compiti.c.report.send": "Send the notice to {names}",
  "ondata.compiti.c.report.sending": "Sending…",
  "ondata.compiti.c.report.cancel": "Cancel",
  "ondata.compiti.c.report.sent": "Notice sent to {names}.",
  "ondata.compiti.c.report.noneSentProject": "No status report submitted for this project.",
  "ondata.compiti.c.report.notify": "{actor} asks you to update the status report of {key}{quote}",

  "ondata.compiti.c.board.incoming": {
    one: "Incoming: 1 {name} to accept",
    other: "Incoming: {count} {name}s to accept",
  },
  "ondata.compiti.c.board.openOne": "Open {key}",
  "ondata.compiti.c.board.openAll": "See them in the backlog",
} satisfies Translation<typeof it>;

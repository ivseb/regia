// "Propose to the committee" (usability review, C33, C37, C39): web/src/pages/ProponiComitato.tsx, the secretary's
// to-do entry (DaFareChiusura.tsx) and the agenda item in the meeting (Governance.tsx).
import type { Translation } from "../types";
import type it from "../it/comitato-proposta";

export default {
  "comitato.propose.open": "Propose to the committee…",
  "comitato.propose.menuHint": "Ask the secretary to put the item on the agenda.",
  "comitato.propose.title": "Propose to the committee",
  "comitato.propose.hint":
    "The committee secretary puts items on the agenda. Here you tell them what you ask the committee to decide: the proposal reaches them as a to-do, with a notice.",
  "comitato.propose.noBodies":
    "No committee has meetings scheduled. The secretary must first set one in the bodies calendar.",
  "comitato.propose.body": "Committee",
  "comitato.propose.bodyOption": "{name} — next meeting on {date}",
  "comitato.propose.ask": "What do you ask them to decide?",
  "comitato.propose.askHint": "For example: approve the budget of 100,000 euro, or note the change of supplier.",
  "comitato.propose.next": "{who} puts it on the agenda. You need do nothing else: you will see here when it is done.",
  "comitato.propose.send": "Send the proposal",
  "comitato.propose.cancel": "Cancel",
  "comitato.propose.sent": "Proposal sent.",
  "comitato.role.secretary": "the secretary {name}",
  "comitato.role.chair": "the chair {name}",
  "comitato.status.title": "Proposals to the committee",
  "comitato.status.open": "Proposed to “{body}” on {when}: {who} puts it on the agenda.",
  "comitato.status.added": "Put on the agenda of “{body}”, meeting of {when}.",
  "comitato.status.addedLink": "Open the meeting",
  "comitato.status.declined": "{who} did not put it on the agenda of “{body}”: “{note}”",
  "comitato.status.declinedNoBy": "It was not put on the agenda of “{body}”: “{note}”",
  "comitato.status.withdrawn": "Withdrawn: it is no longer proposed to “{body}”.",
  "comitato.withdraw.open": "Withdraw the proposal",
  "comitato.withdraw.confirm":
    "Withdraw the proposal to “{body}”? {who} will no longer see it among the things to do and will be notified. The request does not change phase and you can propose it again.",
  "comitato.withdraw.yes": "Yes, withdraw",
  "comitato.withdraw.no": "Cancel",
  "comitato.status.ask": "Asked: “{ask}”",
  "comitato.todo.kind": "Proposal for the committee",
  "comitato.todo.by": "Proposed by {name}",
  "comitato.todo.for": "For “{body}”",
  "comitato.todo.add": "Add it to the next meeting",
  "comitato.todo.noMeeting": "No meetings are scheduled: set one in the bodies calendar.",
  "comitato.todo.calendar": "Open the bodies",
  "comitato.todo.decline": "I will not add it…",
  "comitato.todo.declineWhy": "Why are you not adding it?",
  "comitato.todo.declineWhat": "Whoever proposed it gets a notice and reads your reason.",
  "comitato.todo.declineSend": "Send the reason",
  "comitato.todo.added": "{key} is on the agenda of the meeting of {date}.",
  "comitato.todo.openMeeting": "Open the meeting",
  "comitato.item.ask": "Asked to decide: {ask}",
  "comitato.agenda.addedNotified": "Item added. People notified: {count}.",
  "comitato.agenda.addedLater": "Item added. Members will read it in the meeting notice.",
  "comitato.agenda.addedNobody": "Item added. Nobody to notify: the meeting has no other participants.",
  "comitato.notif.proposal": "{actor} proposes <b>{key}</b> for “{body}”: {ask}. The secretary puts it on the agenda.",
  "comitato.notif.proposalAdded": "<b>{key}</b> is on the agenda of the meeting “{title}” ({body}) of {date}",
  "comitato.notif.proposalDeclined": "The proposal of <b>{key}</b> for “{body}” was not accepted: {reason}",
  "comitato.notif.proposalWithdrawn":
    "{actor} withdrew the proposal of <b>{key}</b> for “{body}”: there is nothing left to put on the agenda",
  "comitato.notif.agendaAdded":
    "{actor} added “{item}” to the agenda of the meeting “{title}” ({body}) of {date} at {time}",
} satisfies Translation<typeof it>;

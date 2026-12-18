// Traduzione inglese di it/committee-proposal.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/committee-proposal";

export default {
  "committee.propose.open": "Propose to the committee…",
  "committee.propose.menuHint": "Ask the secretary to put the item on the agenda.",
  "committee.propose.title": "Propose to the committee",
  "committee.propose.hint":
    "The committee secretary puts items on the agenda. Here you tell them what you ask the committee to decide: the proposal reaches them as a to-do, with a notice.",
  "committee.propose.noBodies":
    "No committee has meetings scheduled. The secretary must first set one in the bodies calendar.",
  "committee.propose.body": "Committee",
  "committee.propose.bodyOption": "{name} — next meeting on {date}",
  "committee.propose.ask": "What do you ask them to decide?",
  "committee.propose.askHint": "For example: approve the budget of 100,000 euro, or note the change of supplier.",
  "committee.propose.next": "{who} puts it on the agenda. You need do nothing else: you will see here when it is done.",
  "committee.propose.send": "Send the proposal",
  "committee.propose.cancel": "Cancel",
  "committee.propose.sent": "Proposal sent.",
  "committee.role.secretary": "the secretary {name}",
  "committee.role.chair": "the chair {name}",
  "committee.status.title": "Proposals to the committee",
  "committee.status.open": "Proposed to “{body}” on {when}: {who} puts it on the agenda.",
  "committee.status.added": "Put on the agenda of “{body}”, meeting of {when}.",
  "committee.status.addedLink": "Open the meeting",
  "committee.status.declined": "{who} did not put it on the agenda of “{body}”: “{note}”",
  "committee.status.declinedNoBy": "It was not put on the agenda of “{body}”: “{note}”",
  "committee.status.withdrawn": "Withdrawn: it is no longer proposed to “{body}”.",
  "committee.withdraw.open": "Withdraw the proposal",
  "committee.withdraw.confirm":
    "Withdraw the proposal to “{body}”? {who} will no longer see it among the things to do and will be notified. The request does not change phase and you can propose it again.",
  "committee.withdraw.yes": "Yes, withdraw",
  "committee.withdraw.no": "Cancel",
  "committee.status.ask": "Asked: “{ask}”",
  "committee.todo.kind": "Proposal for the committee",
  "committee.todo.by": "Proposed by {name}",
  "committee.todo.for": "For “{body}”",
  "committee.todo.add": "Add it to the next meeting",
  "committee.todo.noMeeting": "No meetings are scheduled: set one in the bodies calendar.",
  "committee.todo.calendar": "Open the bodies",
  "committee.todo.decline": "I will not add it…",
  "committee.todo.declineWhy": "Why are you not adding it?",
  "committee.todo.declineWhat": "Whoever proposed it gets a notice and reads your reason.",
  "committee.todo.declineSend": "Send the reason",
  "committee.todo.added": "{key} is on the agenda of the meeting of {date}.",
  "committee.todo.openMeeting": "Open the meeting",
  "committee.item.ask": "Asked to decide: {ask}",
  "committee.agenda.addedNotified": "Item added. People notified: {count}.",
  "committee.agenda.addedLater": "Item added. Members will read it in the meeting notice.",
  "committee.agenda.addedNobody": "Item added. Nobody to notify: the meeting has no other participants.",
  "committee.notif.proposal": "{actor} proposes <b>{key}</b> for “{body}”: {ask}. The secretary puts it on the agenda.",
  "committee.notif.proposalAdded": "<b>{key}</b> is on the agenda of the meeting “{title}” ({body}) of {date}",
  "committee.notif.proposalDeclined": "The proposal of <b>{key}</b> for “{body}” was not accepted: {reason}",
  "committee.notif.proposalWithdrawn":
    "{actor} withdrew the proposal of <b>{key}</b> for “{body}”: there is nothing left to put on the agenda",
  "committee.notif.agendaAdded":
    "{actor} added “{item}” to the agenda of the meeting “{title}” ({body}) of {date} at {time}",
} satisfies Translation<typeof it>;

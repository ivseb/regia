// Requester portal, usability review (C2, C7, C11, C12, C13, C15, B1, B2, B7, B10): questions from whoever follows the
// request with a reply field, the reply to a request sent back to draft, what we will ask of you, step dates, contacts
// of the people following it, "Correct" and "Report a correction", the request followed from Regia.
import type { Source } from "../types";

export default {
  "portale.chiarimento.notif.asked": "{actor} asks you for a clarification on <b>{key}</b>: “{quote}”",
  "portale.chiarimento.notif.answered": "{actor} answered your question on <b>{key}</b>: “{quote}”",
  "portale.chiarimento.notif.returnAnswered": "{actor} replied to what you asked on <b>{key}</b>: “{quote}”",
  "portale.chiarimento.notif.corrected": "{actor} corrected <b>{key}</b> after sending it",

  "portale.home.choose": "What do you need?",
  "portale.home.draftRequest": "Request {key} to send",
  "portale.home.askedTag": "You have been asked a question",
  "portale.home.answer": "Reply",
  "portale.home.answerNamed": "Reply to the question about {title}",
  "portale.home.myRole": "your role: {role}",

  "portale.chiarimento.open.title": {
    one: "You have been asked for a clarification",
    other: "You have been asked {count} questions",
  },
  "portale.chiarimento.open.by": "{name}, {when}",
  "portale.chiarimento.open.byNobody": "Whoever follows the request, {when}",
  "portale.chiarimento.open.to": "Your reply goes to {name}.",
  "portale.chiarimento.open.toTeam": "Your reply goes to whoever follows the request.",
  "portale.chiarimento.open.label": "Your reply",
  "portale.chiarimento.open.send": "Reply",
  "portale.chiarimento.open.readOnly": "Waiting for the reply of the person who opened the request.",
  "portale.chiarimento.history.title": "Questions and answers",
  "portale.chiarimento.history.asked": "Question from {name}, {when}",
  "portale.chiarimento.history.askedNobody": "Question, {when}",
  "portale.chiarimento.history.returned": "Sent back by {name}, {when}",
  "portale.chiarimento.history.returnedNobody": "Sent back, {when}",
  "portale.chiarimento.history.answer": "Answer from {name}, {when}",
  "portale.chiarimento.history.answerNobody": "Answer, {when}",

  "portale.chiarimento.return.title": "Reply to send it again",
  "portale.chiarimento.return.hint":
    "Write what you changed or answer the question above: whoever sent it back reads it. The question and your reply stay on the request.",
  "portale.chiarimento.return.label": "Your reply (required)",
  "portale.chiarimento.return.send": "Reply and send again",
  "portale.chiarimento.return.needed": "Write the reply to be able to send the request again.",

  "portale.chiarimento.docs.title": "What we will ask of you",
  "portale.chiarimento.docs.intro":
    "The documents of this request's project that you write or approve, and where they stand.",
  "portale.chiarimento.docs.phase": "phase “{phase}”",
  "portale.chiarimento.docs.role.author": "You write it",
  "portale.chiarimento.docs.role.approver": "You approve it",
  "portale.chiarimento.docs.role.both": "You write and approve it",
  "portale.chiarimento.docs.status.toWrite": "To write",
  "portale.chiarimento.docs.status.notReady": "Not ready yet: you will read it once it is written",
  "portale.chiarimento.docs.status.inReview": "In review",
  "portale.chiarimento.docs.status.toApprove": "To approve",
  "portale.chiarimento.docs.status.approved": "Approved",
  "portale.chiarimento.docs.open": "Open",
  "portale.chiarimento.docs.openNamed": "Open the document: {name}",

  "portale.chiarimento.nextAsk": "What we need from you",
  "portale.chiarimento.path.since": { one: "for {count} day", other: "for {count} days" },
  "portale.chiarimento.path.today": "since today",

  "portale.chiarimento.followers.group": "Group. You can contact:",
  "portale.chiarimento.followers.write": "Write to {name}",
  "portale.chiarimento.followers.noEmail": "no address given",

  "portale.chiarimento.readOnly":
    "You follow it as {role}: you read it here, editing and replying are up to whoever opened it.",
  "portale.chiarimento.fromRegia.title": "You follow this request from Regia",
  "portale.chiarimento.fromRegia.text":
    "It is not a portal request: you will find it, with all its data, on its Regia page.",
  "portale.chiarimento.fromRegia.open": "Open {key} in Regia",

  "portale.correggi.button": "Correct the request",
  "portale.correggi.hint": "It has not been taken on yet: you can correct it. Whoever follows it gets a notice.",
  "portale.correggi.title": "Correct the request",
  "portale.correggi.intro":
    "The form is already filled in with what you sent. Change what is needed and save: the request stays sent and whoever follows it gets a notice of the correction.",
  "portale.correggi.save": "Save the correction",
  "portale.correggi.saved": "Correction saved: whoever follows it has been notified.",
  "portale.correggi.signal.open": "Report a correction",
  "portale.correggi.signal.hint":
    "Once sent, the request can no longer be edited from here. Write what needs correcting: whoever follows it reads it and corrects it for you.",
  "portale.correggi.signal.label": "What needs correcting",
  "portale.correggi.signal.send": "Send the report",
  "portale.correggi.signal.cancel": "Cancel",
  "portale.correggi.signal.head": "I report a correction:",
  "portale.correggi.signal.sent": "Report sent: whoever follows it reads it in the comments.",

  "portale.chiedi.title": "Clarifications for the requester",
  "portale.chiedi.teaser": "Any doubt about the request? Ask {who}: they reply from the portal and you get a notice.",
  "portale.chiedi.open": "Ask for a clarification",
  "portale.chiedi.label": "What do you want to ask",
  "portale.chiedi.hint":
    "The question goes to {who}, who finds it at the top of the request page in the portal. The request stays in its current phase.",
  "portale.chiedi.send": "Send the question",
  "portale.chiedi.cancel": "Cancel",
  "portale.chiedi.waiting": "No reply yet",
  "portale.chiedi.asked": "Asked to {who}, {when}",
  "portale.chiedi.answered": "{name} replied, {when}",
  "portale.chiedi.returned": "Sent back, {when}",
  "portale.chiedi.noRequester": "the requester",
} satisfies Source;

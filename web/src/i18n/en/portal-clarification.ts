// Traduzione inglese di it/portal-clarification.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "portal.chiarimento.notif.asked": "{actor} asks you for a clarification on <b>{key}</b>: “{quote}”",
  "portal.chiarimento.notif.answered": "{actor} answered your question on <b>{key}</b>: “{quote}”",
  "portal.chiarimento.notif.returnAnswered": "{actor} replied to what you asked on <b>{key}</b>: “{quote}”",
  "portal.chiarimento.notif.corrected": "{actor} corrected <b>{key}</b> after sending it",

  "portal.home.choose": "What do you need?",
  "portal.home.draftRequest": "Request {key} to send",
  "portal.home.askedTag": "You have been asked a question",
  "portal.home.answer": "Reply",
  "portal.home.answerNamed": "Reply to the question about {title}",
  "portal.home.answerTo": "Reply to: {question}",
  "portal.home.questions": "Questions for you",
  "portal.home.myRole": "your role: {role}",

  "portal.chiarimento.open.title": {
    one: "You have been asked for a clarification",
    other: "You have been asked {count} questions",
  },
  "portal.chiarimento.open.by": "{name}, {when}",
  "portal.chiarimento.open.byNobody": "Whoever follows the request, {when}",
  "portal.chiarimento.open.to": "Your reply goes to {name}.",
  "portal.chiarimento.open.toTeam": "Your reply goes to whoever follows the request.",
  "portal.chiarimento.open.label": "Your reply",
  "portal.chiarimento.open.send": "Reply",
  "portal.chiarimento.open.readOnly": "Waiting for the reply of the person who opened the request.",
  "portal.chiarimento.open.sent": "Your reply has reached {name}.",
  "portal.chiarimento.open.sentNobody": "Your reply has been recorded.",
  "portal.chiarimento.open.onlyQuestions": "It is not one of your requests: here you only find what you are asked.",
  "portal.chiarimento.history.title": "Questions and answers",
  "portal.chiarimento.history.asked": "Question from {name}, {when}",
  "portal.chiarimento.history.askedNobody": "Question, {when}",
  "portal.chiarimento.history.returned": "Sent back by {name}, {when}",
  "portal.chiarimento.history.returnedNobody": "Sent back, {when}",
  "portal.chiarimento.history.answer": "Answer from {name}, {when}",
  "portal.chiarimento.history.answerNobody": "Answer, {when}",

  "portal.chiarimento.return.title": "Reply to send it again",
  "portal.chiarimento.return.hint":
    "Write what you changed or answer the question above: whoever sent it back reads it. The question and your reply stay on the request.",
  "portal.chiarimento.return.label": "Your reply (required)",
  "portal.chiarimento.return.send": "Reply and send again",
  "portal.chiarimento.return.needed": "Write the reply to be able to send the request again.",

  "portal.chiarimento.docs.title": "What we will ask of you",
  "portal.chiarimento.docs.intro":
    "The documents of this request's project that you write or approve, and where they stand.",
  "portal.chiarimento.docs.phase": "phase “{phase}”",
  "portal.chiarimento.docs.role.author": "You write it",
  "portal.chiarimento.docs.role.approver": "You approve it",
  "portal.chiarimento.docs.role.both": "You write and approve it",
  "portal.chiarimento.docs.status.toWrite": "To write",
  "portal.chiarimento.docs.status.notReady": "Not ready yet: you will read it once it is written",
  "portal.chiarimento.docs.status.inReview": "In review",
  "portal.chiarimento.docs.status.toApprove": "To approve",
  "portal.chiarimento.docs.status.approved": "Approved",
  "portal.chiarimento.docs.open": "Open",
  "portal.chiarimento.docs.openNamed": "Open the document: {name}",

  "portal.chiarimento.nextAsk": "What we need from you",
  "portal.chiarimento.path.since": { one: "for {count} day", other: "for {count} days" },
  "portal.chiarimento.path.today": "since today",

  "portal.chiarimento.followers.group": "Group. You can contact:",
  "portal.chiarimento.followers.write": "Write to {name}",
  "portal.chiarimento.followers.noEmail": "no address given",

  "portal.chiarimento.readOnly": "You follow it as {role}: you read it here, editing is up to whoever opened it.",
  "portal.chiarimento.fromRegia.title": "You follow this request from Regia",
  "portal.chiarimento.fromRegia.text":
    "It is not a portal request: you will find it, with all its data, on its Regia page.",
  "portal.chiarimento.fromRegia.open": "Open {key} in Regia",

  "portal.fix.button": "Correct the request",
  "portal.fix.hint": "It has not been taken on yet: you can correct it. Whoever follows it gets a notice.",
  "portal.fix.title": "Correct the request",
  "portal.fix.intro":
    "The form is already filled in with what you sent. Change what is needed and save: the request stays sent and whoever follows it gets a notice of the correction.",
  "portal.fix.save": "Save the correction",
  "portal.fix.saved": "Correction saved: whoever follows it has been notified.",
  "portal.fix.signal.open": "Report a correction",
  "portal.fix.signal.hint":
    "Once sent, the request can no longer be edited from here. Write what needs correcting: whoever follows it reads it and corrects it for you.",
  "portal.fix.signal.label": "What needs correcting",
  "portal.fix.signal.send": "Send the report",
  "portal.fix.signal.cancel": "Cancel",
  "portal.fix.signal.head": "I report a correction:",
  "portal.fix.signal.sent": "Report sent: whoever follows it reads it in the comments.",

  "portal.chiedi.title": "Clarifications for the requester",
  "portal.chiedi.teaser": "Any doubt about the request? Ask {who}: they reply from the portal and you get a notice.",
  "portal.chiedi.open": "Ask for a clarification",
  "portal.chiedi.label": "What do you want to ask",
  "portal.chiedi.hint":
    "The question goes to {who}, who finds it at the top of the request page in the portal. The request stays in its current phase.",
  "portal.chiedi.send": "Send the question",
  "portal.chiedi.cancel": "Cancel",
  "portal.chiedi.waiting": "No reply yet",
  "portal.chiedi.asked": "Asked to {who}, {when}",
  "portal.chiedi.answered": "{name} replied, {when}",
  "portal.chiedi.returned": "Sent back, {when}",
  "portal.chiedi.noRequester": "the requester",
} satisfies Source;

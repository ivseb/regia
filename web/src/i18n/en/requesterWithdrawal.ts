// Traduzione inglese di it/requesterWithdrawal.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/requesterWithdrawal";

export default {
  "requesterWithdrawal.button": "I no longer need it",
  "requesterWithdrawal.now.title": "Withdraw the request",
  "requesterWithdrawal.now.what":
    "The request moves to “{to}”: nobody works on it any more. If you change your mind you can resume it: it goes back to Draft and you have to send it again by hand.",
  "requesterWithdrawal.now.why": "Why are you withdrawing it? (optional)",
  "requesterWithdrawal.now.whyRequired": "Why are you withdrawing it?",
  "requesterWithdrawal.now.confirm": "Withdraw the request",
  "requesterWithdrawal.cancel": "Cancel",
  "requesterWithdrawal.ask.title": "Ask to close the request",
  "requesterWithdrawal.ask.what":
    "The request is now being worked on and you cannot withdraw it yourself: {who} closes it. Write why you no longer need it; {who} gets a notice and a to-do, and decides whether to close it or reply to you.",
  "requesterWithdrawal.ask.why": "Why do you no longer need it?",
  "requesterWithdrawal.ask.confirm": "Ask to close it",
  "requesterWithdrawal.pending": "You asked to close it on {when} — {who} decides.",
  "requesterWithdrawal.pendingReason": "Your reason: “{reason}”",
  "requesterWithdrawal.declined": "{who} did not close it. The reply: “{note}”",
  "requesterWithdrawal.declinedNoBy": "It was not closed. The reply: “{note}”",
  "requesterWithdrawal.resume.what":
    "The request goes back to Draft: nobody works on it until you send it again by hand.",
  "requesterWithdrawal.resume.confirm": "Yes, resume it",
  "requesterWithdrawal.todo.kind": "The requester asks to close it",
  "requesterWithdrawal.todo.close": "Close the request",
  "requesterWithdrawal.todo.closeTitle": "Close request {key}",
  "requesterWithdrawal.todo.closeWhat":
    "The request moves to “Withdrawn” with the requester's reason. You can add a note for them (optional).",
  "requesterWithdrawal.todo.note": "Note for the requester",
  "requesterWithdrawal.todo.reply": "Reply without closing it",
  "requesterWithdrawal.todo.replyTitle": "Reply to the requester",
  "requesterWithdrawal.todo.replyWhat":
    "The request stays as it is. Write why you are not closing it: the requester reads it on their request page.",
  "requesterWithdrawal.todo.replySend": "Send the reply",
  "requesterWithdrawal.todo.noClose":
    "From this phase the request cannot be closed with a step: you can reply to the requester.",
  "requesterWithdrawal.todo.done": "Done: {key}.",
  "requesterWithdrawal.notif.closeRequested":
    "{actor} asks to close <b>{key}</b>: it is no longer needed. It is yours to decide: “{quote}”",
  "requesterWithdrawal.notif.closeClosed": "{actor} closed <b>{key}</b>, as you asked",
  "requesterWithdrawal.notif.closeDeclined": "{actor} is not closing <b>{key}</b>: “{quote}”",
} satisfies Translation<typeof it>;

// "I no longer need it" on the portal request page and the reply from whoever follows it
// (web/src/pages/Portal.tsx, web/src/pages/DaFareSezioni.tsx). Usability review, C16 and C17.
import type { Translation } from "../types";
import type it from "../it/ritiroRichiedente";

export default {
  "ritiroRichiedente.button": "I no longer need it",
  "ritiroRichiedente.now.title": "Withdraw the request",
  "ritiroRichiedente.now.what":
    "The request moves to “{to}”: nobody works on it any more. If you change your mind you can resume it: it goes back to Draft and you have to send it again by hand.",
  "ritiroRichiedente.now.why": "Why are you withdrawing it? (optional)",
  "ritiroRichiedente.now.whyRequired": "Why are you withdrawing it?",
  "ritiroRichiedente.now.confirm": "Withdraw the request",
  "ritiroRichiedente.cancel": "Cancel",
  "ritiroRichiedente.ask.title": "Ask to close the request",
  "ritiroRichiedente.ask.what":
    "The request is now being worked on and you cannot withdraw it yourself: {who} closes it. Write why you no longer need it; {who} gets a notice and a to-do, and decides whether to close it or reply to you.",
  "ritiroRichiedente.ask.why": "Why do you no longer need it?",
  "ritiroRichiedente.ask.confirm": "Ask to close it",
  "ritiroRichiedente.pending": "You asked to close it on {when} — {who} decides.",
  "ritiroRichiedente.pendingReason": "Your reason: “{reason}”",
  "ritiroRichiedente.declined": "{who} did not close it. The reply: “{note}”",
  "ritiroRichiedente.declinedNoBy": "It was not closed. The reply: “{note}”",
  "ritiroRichiedente.resume.what":
    "The request goes back to Draft: nobody works on it until you send it again by hand.",
  "ritiroRichiedente.resume.confirm": "Yes, resume it",
  "ritiroRichiedente.todo.kind": "The requester asks to close it",
  "ritiroRichiedente.todo.close": "Close the request",
  "ritiroRichiedente.todo.closeTitle": "Close request {key}",
  "ritiroRichiedente.todo.closeWhat":
    "The request moves to “Withdrawn” with the requester's reason. You can add a note for them (optional).",
  "ritiroRichiedente.todo.note": "Note for the requester",
  "ritiroRichiedente.todo.reply": "Reply without closing it",
  "ritiroRichiedente.todo.replyTitle": "Reply to the requester",
  "ritiroRichiedente.todo.replyWhat":
    "The request stays as it is. Write why you are not closing it: the requester reads it on their request page.",
  "ritiroRichiedente.todo.replySend": "Send the reply",
  "ritiroRichiedente.todo.noClose":
    "From this phase the request cannot be closed with a step: you can reply to the requester.",
  "ritiroRichiedente.todo.done": "Done: {key}.",
  "ritiroRichiedente.notif.closeRequested":
    "{actor} asks to close <b>{key}</b>: it is no longer needed. It is yours to decide: “{quote}”",
  "ritiroRichiedente.notif.closeClosed": "{actor} closed <b>{key}</b>, as you asked",
  "ritiroRichiedente.notif.closeDeclined": "{actor} is not closing <b>{key}</b>: “{quote}”",
} satisfies Translation<typeof it>;

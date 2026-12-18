// Traduzione inglese di it/committees.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/committees";

export default {
  "committees.organi.ambiguous": "There is more than one body of this type ({names}): choose which one decides.",
  "committees.organi.ambiguousShort": "several bodies: choose one",
  "committees.organi.ambiguousWarning":
    "This flow names a type of body, not a specific body, and there is more than one body of that type ({names}). Today the first one by name decides. Open “Edit” and choose which body decides.",
  "committees.organi.o": " or ",

  "committees.seduta.modifica": "Edit",
  "committees.seduta.editTitle": "Meeting date, time and place",
  "committees.seduta.editHelp":
    "Agenda and attendance stay as they are. The requests on the agenda record the change in their history.",
  "committees.seduta.salva": "Save changes",
  "committees.seduta.leave": "Leave as is",
  "committees.seduta.start": "Start the meeting",
  "committees.seduta.startQuestion":
    "Start the meeting now? From then on attendance and decisions are recorded, and the meeting cannot go back to scheduled.",
  "committees.seduta.startConfirm": "Yes, start the meeting",
  "committees.seduta.nonOra": "Not now",
  "committees.seduta.annulla": "Cancel the meeting…",
  "committees.seduta.cancelQuestion":
    "Cancel the meeting? It cannot be reopened: to bring the body together again, schedule a new one. Requests not yet decided go back to the proposals.",
  "committees.seduta.cancelWhy": "Why you are cancelling it",
  "committees.seduta.cancelHelp": "It stays on the meeting and in the history of the requests on the agenda.",
  "committees.seduta.cancelConfirm": "Cancel the meeting",
  "committees.seduta.doNotCancel": "Keep the meeting",
  "committees.seduta.annullata": "Cancelled on {when} by {by}: “{reason}”",

  "committees.fix.open": "Correct the decision…",
  "committees.fix.openAmendment": "Rectify the decision…",
  "committees.fix.aiuto":
    "Replace the decision recorded by mistake with the right one. If it had already moved the request forward or rejected it, the request goes back to approval and gets the right outcome.",
  "committees.fix.helpAmendment":
    "The minutes are approved and do not change: the rectification is a new act, signed by you as chair, that refers to this decision. The request gets the right outcome.",
  "committees.fix.ora": "Recorded decision: {outcome}.",
  "committees.fix.esito": "Right decision",
  "committees.fix.choose": "Choose…",
  "committees.fix.why": "Why you are correcting it",
  "committees.fix.whyPlaceholder": "For example: the committee had deferred it, it was recorded as approved by mistake",
  "committees.fix.conferma": "Correct the decision",
  "committees.fix.confirmAmendment": "Record the rectification",
  "committees.fix.leave": "Leave as is",
  "committees.fix.amended": "rectified",
  "committees.fix.historyTitle": "Corrections of the decision",
  "committees.fix.storia.correction": "Corrected by {by} on {when}: it was “{from}”, now “{to}”. Why: {reason}",
  "committees.fix.storia.rectification":
    "Rectified after the minutes by {by} on {when}: now “{to}”, in the minutes “{from}”. Why: {reason}",

  "committees.conditions.titolo": "Conditions",
  "committees.conditions.aiuto":
    "Each one becomes an item to follow up, with who must meet it and the due date. Without an owner it goes to whoever asked for the approval.",
  "committees.conditions.testo": "Condition {n}",
  "committees.conditions.responsabile": "Who meets it",
  "committees.conditions.whoRequested": "Whoever asked for the approval",
  "committees.conditions.scadenza": "By",
  "committees.conditions.add": "Add a condition",
  "committees.conditions.drop": "Remove",
  "committees.conditions.dropN": "Remove condition {n}",
  "committees.conditions.onePerLine":
    "One condition per line: each one becomes an item to follow up, owned by whoever asked for the approval.",
  "committees.conditions.elenco": "Conditions to meet",
  "committees.conditions.count": { one: "{met} of {count} met", other: "{met} of {count} met" },
  "committees.conditions.di": "owned by {name}",
  "committees.conditions.nessuno": "no owner",
  "committees.conditions.within": "by {date}",
  "committees.conditions.scaduta": "overdue since {date}",
  "committees.conditions.satisfied": "met by {by} on {when}",
  "committees.conditions.mark": "Mark as met",
  "committees.conditions.nota": "How it was met (optional)",
  "committees.conditions.conferma": "Mark as met",
  "committees.conditions.leaveOpen": "Leave open",
  "committees.conditions.riapri": "Reopen",
  "committees.conditions.cambia": "Change owner or due date",
  "committees.conditions.salva": "Save",
  "committees.conditions.leave": "Leave as is",

  "committees.dafare.titolo": "Conditions to meet",
  "committees.dafare.aiuto": "Conditions set by whoever approved, owned by you. Mark them as met from the request.",
  "committees.dafare.postedBy": "set by {name}",
  "committees.dafare.open": "Open the request",

  "committees.storia.reopened": "corrected the decision “{decision}” of the approval ({stage}), reason “{reason}”",
  "committees.storia.conditionMet": "marked the condition “{condition}” as met",
  "committees.storia.conditionReopened": "reopened the condition “{condition}”",
  "committees.storia.meetingMoved": "moved the {body} meeting to {when}",
  "committees.storia.meetingCancelled": "cancelled the {body} meeting of {when}, reason “{reason}”",
  "committees.storia.decisionCorrected":
    "corrected the {body} decision in the meeting of {when}: now {outcome}, reason “{reason}”",
  "committees.storia.decisionAmended":
    "rectified after the minutes the {body} decision in the meeting of {when}: now {outcome}, reason “{reason}”",
} satisfies Translation<typeof it>;

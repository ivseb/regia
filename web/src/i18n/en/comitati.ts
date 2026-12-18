// Committees (usability review, third wave): specific body in “Who approves” (G9), editable meeting and
// cancellation with a reason (G10), corrected and rectified decisions (G11), conditions as items (G12).
import type { Translation } from "../types";
import type it from "../it/comitati";

export default {
  "comitati.organi.ambiguo": "There is more than one body of this type ({names}): choose which one decides.",
  "comitati.organi.ambiguoBreve": "several bodies: choose one",
  "comitati.organi.ambiguoAvviso":
    "This flow names a type of body, not a specific body, and there is more than one body of that type ({names}). Today the first one by name decides. Open “Edit” and choose which body decides.",
  "comitati.organi.o": " or ",

  "comitati.seduta.modifica": "Edit",
  "comitati.seduta.modificaTitolo": "Meeting date, time and place",
  "comitati.seduta.modificaAiuto":
    "Agenda and attendance stay as they are. The requests on the agenda record the change in their history.",
  "comitati.seduta.salva": "Save changes",
  "comitati.seduta.lascia": "Leave as is",
  "comitati.seduta.inizia": "Start the meeting",
  "comitati.seduta.iniziaDomanda":
    "Start the meeting now? From then on attendance and decisions are recorded, and the meeting cannot go back to scheduled.",
  "comitati.seduta.iniziaConferma": "Yes, start the meeting",
  "comitati.seduta.nonOra": "Not now",
  "comitati.seduta.annulla": "Cancel the meeting…",
  "comitati.seduta.annullaDomanda":
    "Cancel the meeting? It cannot be reopened: to bring the body together again, schedule a new one. Requests not yet decided go back to the proposals.",
  "comitati.seduta.annullaPerche": "Why you are cancelling it",
  "comitati.seduta.annullaAiuto": "It stays on the meeting and in the history of the requests on the agenda.",
  "comitati.seduta.annullaConferma": "Cancel the meeting",
  "comitati.seduta.nonAnnullare": "Keep the meeting",
  "comitati.seduta.annullata": "Cancelled on {when} by {by}: “{reason}”",

  "comitati.correggi.apri": "Correct the decision…",
  "comitati.correggi.apriRettifica": "Rectify the decision…",
  "comitati.correggi.aiuto":
    "Replace the decision recorded by mistake with the right one. If it had already moved the request forward or rejected it, the request goes back to approval and gets the right outcome.",
  "comitati.correggi.aiutoRettifica":
    "The minutes are approved and do not change: the rectification is a new act, signed by you as chair, that refers to this decision. The request gets the right outcome.",
  "comitati.correggi.ora": "Recorded decision: {outcome}.",
  "comitati.correggi.esito": "Right decision",
  "comitati.correggi.scegli": "Choose…",
  "comitati.correggi.perche": "Why you are correcting it",
  "comitati.correggi.perchePh": "For example: the committee had deferred it, it was recorded as approved by mistake",
  "comitati.correggi.conferma": "Correct the decision",
  "comitati.correggi.confermaRettifica": "Record the rectification",
  "comitati.correggi.lascia": "Leave as is",
  "comitati.correggi.rettificata": "rectified",
  "comitati.correggi.storiaTitolo": "Corrections of the decision",
  "comitati.correggi.storia.correction": "Corrected by {by} on {when}: it was “{from}”, now “{to}”. Why: {reason}",
  "comitati.correggi.storia.rectification":
    "Rectified after the minutes by {by} on {when}: now “{to}”, in the minutes “{from}”. Why: {reason}",

  "comitati.condizioni.titolo": "Conditions",
  "comitati.condizioni.aiuto":
    "Each one becomes an item to follow up, with who must meet it and the due date. Without an owner it goes to whoever asked for the approval.",
  "comitati.condizioni.testo": "Condition {n}",
  "comitati.condizioni.responsabile": "Who meets it",
  "comitati.condizioni.chiHaChiesto": "Whoever asked for the approval",
  "comitati.condizioni.scadenza": "By",
  "comitati.condizioni.aggiungi": "Add a condition",
  "comitati.condizioni.togli": "Remove",
  "comitati.condizioni.togliN": "Remove condition {n}",
  "comitati.condizioni.unaPerRiga":
    "One condition per line: each one becomes an item to follow up, owned by whoever asked for the approval.",
  "comitati.condizioni.elenco": "Conditions to meet",
  "comitati.condizioni.conteggio": { one: "{met} of {count} met", other: "{met} of {count} met" },
  "comitati.condizioni.di": "owned by {name}",
  "comitati.condizioni.nessuno": "no owner",
  "comitati.condizioni.entro": "by {date}",
  "comitati.condizioni.scaduta": "overdue since {date}",
  "comitati.condizioni.soddisfatta": "met by {by} on {when}",
  "comitati.condizioni.segna": "Mark as met",
  "comitati.condizioni.nota": "How it was met (optional)",
  "comitati.condizioni.conferma": "Mark as met",
  "comitati.condizioni.lasciaAperta": "Leave open",
  "comitati.condizioni.riapri": "Reopen",
  "comitati.condizioni.cambia": "Change owner or due date",
  "comitati.condizioni.salva": "Save",
  "comitati.condizioni.lascia": "Leave as is",

  "comitati.dafare.titolo": "Conditions to meet",
  "comitati.dafare.aiuto": "Conditions set by whoever approved, owned by you. Mark them as met from the request.",
  "comitati.dafare.postaDa": "set by {name}",
  "comitati.dafare.apri": "Open the request",

  "comitati.storia.riaperta": "corrected the decision “{decision}” of the approval ({stage}), reason “{reason}”",
  "comitati.storia.condizioneSoddisfatta": "marked the condition “{condition}” as met",
  "comitati.storia.condizioneRiaperta": "reopened the condition “{condition}”",
  "comitati.storia.sedutaSpostata": "moved the {body} meeting to {when}",
  "comitati.storia.sedutaAnnullata": "cancelled the {body} meeting of {when}, reason “{reason}”",
  "comitati.storia.decisioneCorretta":
    "corrected the {body} decision in the meeting of {when}: now {outcome}, reason “{reason}”",
  "comitati.storia.decisioneRettificata":
    "rectified after the minutes the {body} decision in the meeting of {when}: now {outcome}, reason “{reason}”",
} satisfies Translation<typeof it>;

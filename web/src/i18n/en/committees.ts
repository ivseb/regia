// Traduzione inglese di it/committees.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/committees";

export default {
  "committees.organi.ambiguo": "There is more than one body of this type ({names}): choose which one decides.",
  "committees.organi.ambiguoBreve": "several bodies: choose one",
  "committees.organi.ambiguoAvviso":
    "This flow names a type of body, not a specific body, and there is more than one body of that type ({names}). Today the first one by name decides. Open “Edit” and choose which body decides.",
  "committees.organi.o": " or ",

  "committees.seduta.modifica": "Edit",
  "committees.seduta.modificaTitolo": "Meeting date, time and place",
  "committees.seduta.modificaAiuto":
    "Agenda and attendance stay as they are. The requests on the agenda record the change in their history.",
  "committees.seduta.salva": "Save changes",
  "committees.seduta.lascia": "Leave as is",
  "committees.seduta.inizia": "Start the meeting",
  "committees.seduta.iniziaDomanda":
    "Start the meeting now? From then on attendance and decisions are recorded, and the meeting cannot go back to scheduled.",
  "committees.seduta.iniziaConferma": "Yes, start the meeting",
  "committees.seduta.nonOra": "Not now",
  "committees.seduta.annulla": "Cancel the meeting…",
  "committees.seduta.annullaDomanda":
    "Cancel the meeting? It cannot be reopened: to bring the body together again, schedule a new one. Requests not yet decided go back to the proposals.",
  "committees.seduta.annullaPerche": "Why you are cancelling it",
  "committees.seduta.annullaAiuto": "It stays on the meeting and in the history of the requests on the agenda.",
  "committees.seduta.annullaConferma": "Cancel the meeting",
  "committees.seduta.nonAnnullare": "Keep the meeting",
  "committees.seduta.annullata": "Cancelled on {when} by {by}: “{reason}”",

  "committees.correggi.apri": "Correct the decision…",
  "committees.correggi.apriRettifica": "Rectify the decision…",
  "committees.correggi.aiuto":
    "Replace the decision recorded by mistake with the right one. If it had already moved the request forward or rejected it, the request goes back to approval and gets the right outcome.",
  "committees.correggi.aiutoRettifica":
    "The minutes are approved and do not change: the rectification is a new act, signed by you as chair, that refers to this decision. The request gets the right outcome.",
  "committees.correggi.ora": "Recorded decision: {outcome}.",
  "committees.correggi.esito": "Right decision",
  "committees.correggi.scegli": "Choose…",
  "committees.correggi.perche": "Why you are correcting it",
  "committees.correggi.perchePh": "For example: the committee had deferred it, it was recorded as approved by mistake",
  "committees.correggi.conferma": "Correct the decision",
  "committees.correggi.confermaRettifica": "Record the rectification",
  "committees.correggi.lascia": "Leave as is",
  "committees.correggi.rettificata": "rectified",
  "committees.correggi.storiaTitolo": "Corrections of the decision",
  "committees.correggi.storia.correction": "Corrected by {by} on {when}: it was “{from}”, now “{to}”. Why: {reason}",
  "committees.correggi.storia.rectification":
    "Rectified after the minutes by {by} on {when}: now “{to}”, in the minutes “{from}”. Why: {reason}",

  "committees.condizioni.titolo": "Conditions",
  "committees.condizioni.aiuto":
    "Each one becomes an item to follow up, with who must meet it and the due date. Without an owner it goes to whoever asked for the approval.",
  "committees.condizioni.testo": "Condition {n}",
  "committees.condizioni.responsabile": "Who meets it",
  "committees.condizioni.chiHaChiesto": "Whoever asked for the approval",
  "committees.condizioni.scadenza": "By",
  "committees.condizioni.aggiungi": "Add a condition",
  "committees.condizioni.togli": "Remove",
  "committees.condizioni.togliN": "Remove condition {n}",
  "committees.condizioni.unaPerRiga":
    "One condition per line: each one becomes an item to follow up, owned by whoever asked for the approval.",
  "committees.condizioni.elenco": "Conditions to meet",
  "committees.condizioni.conteggio": { one: "{met} of {count} met", other: "{met} of {count} met" },
  "committees.condizioni.di": "owned by {name}",
  "committees.condizioni.nessuno": "no owner",
  "committees.condizioni.entro": "by {date}",
  "committees.condizioni.scaduta": "overdue since {date}",
  "committees.condizioni.soddisfatta": "met by {by} on {when}",
  "committees.condizioni.segna": "Mark as met",
  "committees.condizioni.nota": "How it was met (optional)",
  "committees.condizioni.conferma": "Mark as met",
  "committees.condizioni.lasciaAperta": "Leave open",
  "committees.condizioni.riapri": "Reopen",
  "committees.condizioni.cambia": "Change owner or due date",
  "committees.condizioni.salva": "Save",
  "committees.condizioni.lascia": "Leave as is",

  "committees.dafare.titolo": "Conditions to meet",
  "committees.dafare.aiuto": "Conditions set by whoever approved, owned by you. Mark them as met from the request.",
  "committees.dafare.postaDa": "set by {name}",
  "committees.dafare.apri": "Open the request",

  "committees.storia.riaperta": "corrected the decision “{decision}” of the approval ({stage}), reason “{reason}”",
  "committees.storia.condizioneSoddisfatta": "marked the condition “{condition}” as met",
  "committees.storia.condizioneRiaperta": "reopened the condition “{condition}”",
  "committees.storia.sedutaSpostata": "moved the {body} meeting to {when}",
  "committees.storia.sedutaAnnullata": "cancelled the {body} meeting of {when}, reason “{reason}”",
  "committees.storia.decisioneCorretta":
    "corrected the {body} decision in the meeting of {when}: now {outcome}, reason “{reason}”",
  "committees.storia.decisioneRettificata":
    "rectified after the minutes the {body} decision in the meeting of {when}: now {outcome}, reason “{reason}”",
} satisfies Translation<typeof it>;

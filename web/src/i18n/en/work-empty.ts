// Traduzione inglese di it/work-empty.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/work-empty";

export default {
  "work.vuoti.business_request.titolo": "No requests yet",
  "work.vuoti.business_request.testo":
    "A request is the proposal of a piece of work or an investment: from here it goes through evaluation to a decision.",
  "work.vuoti.business_request.azione": "Create the first request",
  "work.vuoti.risk.titolo": "No risks registered",
  "work.vuoti.risk.testo":
    "The register keeps risks with likelihood, impact and treatment. Register the first one, even if it is only to be reviewed.",
  "work.vuoti.risk.azione": "Register the first risk",
  "work.vuoti.incident.titolo": "No incidents registered",
  "work.vuoti.incident.testo":
    "An incident is opened here when something breaks: deadlines and notifications to the authorities start from it.",
  "work.vuoti.incident.azione": "Go to incidents",
  "work.vuoti.control.titolo": "No controls",
  "work.vuoti.control.testo":
    "A control is what you do to meet a regulatory requirement, with its evidence. It is created from compliance.",
  "work.vuoti.control.azione": "Go to controls",
  "work.vuoti.page.titolo": "No documents",
  "work.vuoti.page.testo": "Documents live in documentation spaces: runbooks, architecture decisions, policies.",
  "work.vuoti.page.azione": "Go to documents",
  "work.vuoti.application.titolo": "No applications",
  "work.vuoti.application.testo":
    "The application catalog links requests, risks, controls and releases to what you really use.",
  "work.vuoti.application.azione": "Go to the catalog",
  "work.vuoti.logical_asset.titolo": "No assets",
  "work.vuoti.logical_asset.testo": "Assets are the systems, data and services the applications rely on.",
  "work.vuoti.logical_asset.azione": "Go to the catalog",
  "work.vuoti.impact.titolo": "No impacts",
  "work.vuoti.impact.testo":
    "An impact is born when a request touches an application or a team: it shows up here by itself.",
  "work.vuoti.modello": "Or start from a template",

  "work.vuoti.board.titolo": "The board is empty",
  "work.vuoti.board.testo":
    "Work shows up here when a team takes it on. Create the first story from the backlog; if you typed a filter, remove it.",
  "work.vuoti.board.azione": "Go to the backlog",

  "work.vuoti.rischi.titolo": "No open risks",
  "work.vuoti.rischi.testo":
    "The register keeps risks with likelihood, impact and treatment. Register the first one, even if it is only to be reviewed.",
  "work.vuoti.rischi.azione": "Register the first risk",

  "work.vuoti.conformita.modello": "Start from a template",

  "work.vuoti.documenti.titolo": "No documentation spaces",
  "work.vuoti.documenti.testo":
    "A space gathers the pages of a working group. Runbooks, architecture decisions and policies already have their templates.",
  "work.vuoti.documenti.azione": "Create the first space",
} satisfies Translation<typeof it>;

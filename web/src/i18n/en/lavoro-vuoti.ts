import type { Translation } from "../types";
import type it from "../it/lavoro-vuoti";

export default {
  "lavoro.vuoti.business_request.titolo": "No requests yet",
  "lavoro.vuoti.business_request.testo":
    "A request is the proposal of a piece of work or an investment: from here it goes through evaluation to a decision.",
  "lavoro.vuoti.business_request.azione": "Create the first request",
  "lavoro.vuoti.risk.titolo": "No risks registered",
  "lavoro.vuoti.risk.testo":
    "The register keeps risks with likelihood, impact and treatment. Register the first one, even if it is only to be reviewed.",
  "lavoro.vuoti.risk.azione": "Register the first risk",
  "lavoro.vuoti.incident.titolo": "No incidents registered",
  "lavoro.vuoti.incident.testo":
    "An incident is opened here when something breaks: deadlines and notifications to the authorities start from it.",
  "lavoro.vuoti.incident.azione": "Go to incidents",
  "lavoro.vuoti.control.titolo": "No controls",
  "lavoro.vuoti.control.testo":
    "A control is what you do to meet a regulatory requirement, with its evidence. It is created from compliance.",
  "lavoro.vuoti.control.azione": "Go to controls",
  "lavoro.vuoti.page.titolo": "No documents",
  "lavoro.vuoti.page.testo": "Documents live in documentation spaces: runbooks, architecture decisions, policies.",
  "lavoro.vuoti.page.azione": "Go to documents",
  "lavoro.vuoti.application.titolo": "No applications",
  "lavoro.vuoti.application.testo":
    "The application catalog links requests, risks, controls and releases to what you really use.",
  "lavoro.vuoti.application.azione": "Go to the catalog",
  "lavoro.vuoti.logical_asset.titolo": "No assets",
  "lavoro.vuoti.logical_asset.testo": "Assets are the systems, data and services the applications rely on.",
  "lavoro.vuoti.logical_asset.azione": "Go to the catalog",
  "lavoro.vuoti.impact.titolo": "No impacts",
  "lavoro.vuoti.impact.testo":
    "An impact is born when a request touches an application or a team: it shows up here by itself.",
  "lavoro.vuoti.modello": "Or start from a template",

  "lavoro.vuoti.board.titolo": "The board is empty",
  "lavoro.vuoti.board.testo":
    "Work shows up here when a team takes it on. Create the first story from the backlog; if you typed a filter, remove it.",
  "lavoro.vuoti.board.azione": "Go to the backlog",

  "lavoro.vuoti.rischi.titolo": "No open risks",
  "lavoro.vuoti.rischi.testo":
    "The register keeps risks with likelihood, impact and treatment. Register the first one, even if it is only to be reviewed.",
  "lavoro.vuoti.rischi.azione": "Register the first risk",

  "lavoro.vuoti.conformita.modello": "Start from a template",

  "lavoro.vuoti.documenti.titolo": "No documentation spaces",
  "lavoro.vuoti.documenti.testo":
    "A space gathers the pages of a working group. Runbooks, architecture decisions and policies already have their templates.",
  "lavoro.vuoti.documenti.azione": "Create the first space",
} satisfies Translation<typeof it>;

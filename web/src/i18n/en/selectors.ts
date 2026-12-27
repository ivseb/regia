// Traduzione inglese di it/selectors.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/selectors";

export default {
  "selectors.annulla": "Cancel",
  "selectors.change.richiesta": "Request",
  "selectors.change.cerca": "Search the request by title or key",
  "selectors.change.collega": "Link",
  "selectors.change.detach": "Unlink from the request",
  "selectors.change.cambia": "Change request",
  "selectors.change.open": "Link to a request",
  "selectors.change.nessuna": "No request linked to the change.",
  "selectors.change.aiuto":
    "The request's demand manager, PM or PMO can do this. Releases, tests and certification follow the change.",
  "selectors.drop": "Remove",
  "selectors.add": "Add",
  "selectors.req.requisiti": "Requirements",
  "selectors.req.cerca": "Search by article or title",
  "selectors.req.firstRegulation": "Choose the regulation first",
  "selectors.req.helpPartial":
    "Choose the regulation, then one or more requirements; tick “partial” if the control covers only part of them.",
  "selectors.regola.references": "Requirements",
  "selectors.regola.tutti": "All the regulation's requirements",
  "selectors.raccolta.titolo": "Automatic collection: where the evidence comes from",
  "selectors.raccolta.gate": "Release gate decisions",
  "selectors.raccolta.certificazione": "Release certifications",
  "selectors.raccolta.test": "Change tests",
  "selectors.raccolta.continuita": "Business continuity tests",
  "selectors.raccolta.logins": "Access reviews",
  "selectors.evidenza.allegato": "attachment",
  "selectors.evidenza.file": "Files to attach",
  "selectors.evidenza.pagina": "Knowledge page",
  "selectors.evidenza.searchPage": "Search the page by title",
  "selectors.evidenza.searchProcess": "Search the process by name",
  "selectors.evidenza.perimetro.application": "Application",
  "selectors.evidenza.perimetro.process": "Process",
  "selectors.evidenza.perimetro.legal_entity": "Legal entity",
  "selectors.rischio.exposed": "Application, asset, supplier, project, request or control to link",
  "selectors.rischio.impacted": "Application, asset or risk to link",
  "selectors.ciclo.sconosciuto":
    "Regia knows no change numbered {number}: the tests count for the certification and the gate only once the pipeline sends it. Check the spelling.",
  "selectors.ciclo.vaBene": "The number is right",
  "selectors.seduta.cerca": "Search request or project by title",
  "selectors.budget.elemento": "Request or project",
  "selectors.budget.guida": "Budget of the request for the fiscal year {fy}: add the lines and submit it for approval.",
  "selectors.budget.createAndSend": "Create and submit for approval",
  "selectors.seduta.punto": "Request or project to add",
} satisfies Translation<typeof it>;

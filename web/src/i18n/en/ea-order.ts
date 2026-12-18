// Traduzione inglese di it/ea-order.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/ea-order";

export default {
  "ea.order.gruppoCatalogo": "Catalogue",
  "ea.order.gruppoAnalisi": "Analysis",
  "ea.order.impostazioni": "Architecture settings",
  "ea.order.impostazioniBreve": "Settings",
  "ea.order.impostazioniIntro":
    "Configure here what the working pages rely on but rarely change: the relation types between elements, the technology catalogue and the analysis thresholds.",
  "ea.order.impostazioniPermesso": "You need permission to edit the architecture to see and change the settings.",
  "ea.order.siSblocca": "Filling it in unlocks:",
  "ea.order.aggiungiPrimaMano": "Add the first one by hand",
  "ea.order.importaCsv": "Import from CSV",
  "ea.order.esempio": "Two-row example (copy it into a .csv file)",
  "ea.order.copiaEsempio": "Copy the example",
  "ea.order.chiediChiCura":
    "To get started you need someone who can edit the architecture: ask your architecture owner.",
  "ea.order.tipiRimando": "Relation types are managed in {link}.",
  "ea.order.tecnologieRimando": "The technology catalogue and the thresholds are managed in {link}.",
  "ea.order.deps.vuotaTitolo": "No dependencies declared",
  "ea.order.deps.vuotaCosa":
    "A dependency says that one application calls another, reads its data or sends it events. It tells you who is affected if something stops.",
  "ea.order.deps.vuotaSblocca":
    "impact analysis on the map (today it only shows «is composed of»), the links in the C4 diagrams and the list of dependents on each application's page.",
  "ea.order.cap.vuotaTitolo": "No capabilities defined",
  "ea.order.cap.vuotaCosa":
    "A capability is something the organisation can do (for example «Payments»), however it does it. It is linked to the applications that support it.",
  "ea.order.cap.vuotaSblocca":
    "coverage (where an application is missing and where there are too many), the business impact analysis (BIA) and reading the map by business function.",
  "ea.order.rat.doveSiValuta": "Rate it from each application's page.",
  "ea.order.rat.daValutare": { one: "{count} application to rate", other: "{count} applications to rate" },
  "ea.order.rat.comeSiValuta":
    "The TIME rating (tolerate, invest, migrate, eliminate) is given from each application's page: open a name below.",
  "ea.order.rat.vaiTabella": "Or rate them right away in the table further down.",
  "ea.order.rat.eAltre": "and {count} more",
  "ea.order.rat.tecVuotaTitolo": "No technologies in the catalogue",
  "ea.order.rat.tecVuotaCosa":
    "Technologies are languages, frameworks, products and databases with their end-of-support dates. They are created once in the catalogue and then assigned from each application's page.",
  "ea.order.rat.tecVuotaSblocca": "end-of-support deadlines on this page and databases in the C4 diagrams.",
  "ea.order.rat.tecAggiungi": "Add the first technology",
  "ea.order.sezione.senzaDipendenze":
    "No dependencies declared: the diagrams and the impact analysis for this application stay empty.",
  "ea.order.sezione.noCatalogo": "No technologies in the catalogue: add them in {link}.",
  "ea.order.mappa.unTipo":
    "This map has only one kind of link («{type}»). Dependencies between applications (calls, data, events) are declared in Dependencies: without them the impact analysis stays empty.",
  "ea.order.mappa.nessunCollegamento": "The map has no links: without dependencies the impact analysis stays empty.",
  "ea.order.mappa.vaiDipendenze": "Go to Dependencies",
} satisfies Translation<typeof it>;

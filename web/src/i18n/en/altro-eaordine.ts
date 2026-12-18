// Architecture area: working order (Catalogue → Analysis), explanatory empty states, settings.
import type { Translation } from "../types";
import type it from "../it/altro-eaordine";

export default {
  "altro.eaordine.gruppoCatalogo": "Catalogue",
  "altro.eaordine.gruppoAnalisi": "Analysis",
  "altro.eaordine.impostazioni": "Architecture settings",
  "altro.eaordine.impostazioniBreve": "Settings",
  "altro.eaordine.impostazioniIntro":
    "Configure here what the working pages rely on but rarely change: the relation types between elements, the technology catalogue and the analysis thresholds.",
  "altro.eaordine.impostazioniPermesso": "You need permission to edit the architecture to see and change the settings.",
  "altro.eaordine.siSblocca": "Filling it in unlocks:",
  "altro.eaordine.aggiungiPrimaMano": "Add the first one by hand",
  "altro.eaordine.importaCsv": "Import from CSV",
  "altro.eaordine.esempio": "Two-row example (copy it into a .csv file)",
  "altro.eaordine.copiaEsempio": "Copy the example",
  "altro.eaordine.chiediChiCura":
    "To get started you need someone who can edit the architecture: ask your architecture owner.",
  "altro.eaordine.tipiRimando": "Relation types are managed in {link}.",
  "altro.eaordine.tecnologieRimando": "The technology catalogue and the thresholds are managed in {link}.",
  "altro.eaordine.deps.vuotaTitolo": "No dependencies declared",
  "altro.eaordine.deps.vuotaCosa":
    "A dependency says that one application calls another, reads its data or sends it events. It tells you who is affected if something stops.",
  "altro.eaordine.deps.vuotaSblocca":
    "impact analysis on the map (today it only shows «is composed of»), the links in the C4 diagrams and the list of dependents on each application's page.",
  "altro.eaordine.cap.vuotaTitolo": "No capabilities defined",
  "altro.eaordine.cap.vuotaCosa":
    "A capability is something the organisation can do (for example «Payments»), however it does it. It is linked to the applications that support it.",
  "altro.eaordine.cap.vuotaSblocca":
    "coverage (where an application is missing and where there are too many), the business impact analysis (BIA) and reading the map by business function.",
  "altro.eaordine.rat.doveSiValuta": "Rate it from each application's page.",
  "altro.eaordine.rat.daValutare": { one: "{count} application to rate", other: "{count} applications to rate" },
  "altro.eaordine.rat.comeSiValuta":
    "The TIME rating (tolerate, invest, migrate, eliminate) is given from each application's page: open a name below.",
  "altro.eaordine.rat.vaiTabella": "Or rate them right away in the table further down.",
  "altro.eaordine.rat.eAltre": "and {count} more",
  "altro.eaordine.rat.tecVuotaTitolo": "No technologies in the catalogue",
  "altro.eaordine.rat.tecVuotaCosa":
    "Technologies are languages, frameworks, products and databases with their end-of-support dates. They are created once in the catalogue and then assigned from each application's page.",
  "altro.eaordine.rat.tecVuotaSblocca": "end-of-support deadlines on this page and databases in the C4 diagrams.",
  "altro.eaordine.rat.tecAggiungi": "Add the first technology",
  "altro.eaordine.sezione.senzaDipendenze":
    "No dependencies declared: the diagrams and the impact analysis for this application stay empty.",
  "altro.eaordine.sezione.noCatalogo": "No technologies in the catalogue: add them in {link}.",
  "altro.eaordine.mappa.unTipo":
    "This map has only one kind of link («{type}»). Dependencies between applications (calls, data, events) are declared in Dependencies: without them the impact analysis stays empty.",
  "altro.eaordine.mappa.nessunCollegamento":
    "The map has no links: without dependencies the impact analysis stays empty.",
  "altro.eaordine.mappa.vaiDipendenze": "Go to Dependencies",
} satisfies Translation<typeof it>;

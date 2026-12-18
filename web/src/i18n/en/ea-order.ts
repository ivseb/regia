// Traduzione inglese di it/ea-order.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/ea-order";

export default {
  "ea.order.catalogGroup": "Catalogue",
  "ea.order.analysisGroup": "Analysis",
  "ea.order.impostazioni": "Architecture settings",
  "ea.order.settingsShort": "Settings",
  "ea.order.settingsIntro":
    "Configure here what the working pages rely on but rarely change: the relation types between elements, the technology catalogue and the analysis thresholds.",
  "ea.order.settingsPermission": "You need permission to edit the architecture to see and change the settings.",
  "ea.order.unlocks": "Filling it in unlocks:",
  "ea.order.addFirstHand": "Add the first one by hand",
  "ea.order.importCsv": "Import from CSV",
  "ea.order.esempio": "Two-row example (copy it into a .csv file)",
  "ea.order.copyExample": "Copy the example",
  "ea.order.askWhoCares": "To get started you need someone who can edit the architecture: ask your architecture owner.",
  "ea.order.typesPointer": "Relation types are managed in {link}.",
  "ea.order.technologiesPointer": "The technology catalogue and the thresholds are managed in {link}.",
  "ea.order.deps.emptyStateTitle": "No dependencies declared",
  "ea.order.deps.emptyStateWhat":
    "A dependency says that one application calls another, reads its data or sends it events. It tells you who is affected if something stops.",
  "ea.order.deps.emptyStateUnlock":
    "impact analysis on the map (today it only shows «is composed of»), the links in the C4 diagrams and the list of dependents on each application's page.",
  "ea.order.cap.emptyStateTitle": "No capabilities defined",
  "ea.order.cap.emptyStateWhat":
    "A capability is something the organisation can do (for example «Payments»), however it does it. It is linked to the applications that support it.",
  "ea.order.cap.emptyStateUnlock":
    "coverage (where an application is missing and where there are too many), the business impact analysis (BIA) and reading the map by business function.",
  "ea.order.rat.doveSiValuta": "Rate it from each application's page.",
  "ea.order.rat.toAssess": { one: "{count} application to rate", other: "{count} applications to rate" },
  "ea.order.rat.comeSiValuta":
    "The TIME rating (tolerate, invest, migrate, eliminate) is given from each application's page: open a name below.",
  "ea.order.rat.vaiTabella": "Or rate them right away in the table further down.",
  "ea.order.rat.andOthers": "and {count} more",
  "ea.order.rat.tecEmptyTitle": "No technologies in the catalogue",
  "ea.order.rat.tecEmptyWhat":
    "Technologies are languages, frameworks, products and databases with their end-of-support dates. They are created once in the catalogue and then assigned from each application's page.",
  "ea.order.rat.tecEmptyUnlock": "end-of-support deadlines on this page and databases in the C4 diagrams.",
  "ea.order.rat.tecAdd": "Add the first technology",
  "ea.order.sezione.noDependencies":
    "No dependencies declared: the diagrams and the impact analysis for this application stay empty.",
  "ea.order.sezione.noCatalogue": "No technologies in the catalogue: add them in {link}.",
  "ea.order.mappa.aType":
    "This map has only one kind of link («{type}»). Dependencies between applications (calls, data, events) are declared in Dependencies: without them the impact analysis stays empty.",
  "ea.order.mappa.noLink": "The map has no links: without dependencies the impact analysis stays empty.",
  "ea.order.mappa.goToDependencies": "Go to Dependencies",
} satisfies Translation<typeof it>;

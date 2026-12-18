import type { Translation } from "../types";
import type it from "../it/valutazioni-progetto";

export default {
  "valutazioni.progetto.section.noneProject":
    "No reviews on the project. They open from the rules of the project and work package processes, or by hand.",
  "valutazioni.progetto.section.noneWp": "No reviews on this work package.",
  "valutazioni.progetto.section.wholeProject": "Whole project",
  "valutazioni.progetto.section.perProject": "per project",
  "valutazioni.progetto.section.perWp": "per work package",
  "valutazioni.progetto.section.workPackage": "Work package",
  "valutazioni.progetto.section.chooseWp": "Choose the work package",
  "valutazioni.progetto.section.projectOpen": "{n} mandatory open on the project",
  "valutazioni.progetto.section.wpOpen": "{n} mandatory open on the work packages",
  "valutazioni.progetto.review.project": "Project",
  "valutazioni.progetto.review.workPackage": "Work package",
  "valutazioni.progetto.config.perProgetto": "Per project",
  "valutazioni.progetto.config.perWp": "Per work package (application)",
  "valutazioni.progetto.config.interoProgetto": "Whole project",
  "valutazioni.progetto.config.ogniWp": "Each work package (application)",
  "valutazioni.progetto.config.ambitoHint":
    "Request and impact: the rules of the request process. Project and work package: the rules of the project and work package processes.",
  "valutazioni.progetto.regole.soloWp": "Only for work packages with",
  "valutazioni.progetto.regole.open_reviewWp": "open the review “{name}” (only for work packages with {condition})",
} satisfies Translation<typeof it>;

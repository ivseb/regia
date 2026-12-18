// Traduzione inglese di it/assessments-project.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/assessments-project";

export default {
  "assessments.progetto.section.noneProject":
    "No reviews on the project. They open from the rules of the project and work package processes, or by hand.",
  "assessments.progetto.section.noneWp": "No reviews on this work package.",
  "assessments.progetto.section.wholeProject": "Whole project",
  "assessments.progetto.section.perProject": "per project",
  "assessments.progetto.section.perWp": "per work package",
  "assessments.progetto.section.workPackage": "Work package",
  "assessments.progetto.section.chooseWp": "Choose the work package",
  "assessments.progetto.section.projectOpen": "{n} mandatory open on the project",
  "assessments.progetto.section.wpOpen": "{n} mandatory open on the work packages",
  "assessments.progetto.review.project": "Project",
  "assessments.progetto.review.workPackage": "Work package",
  "assessments.progetto.config.perProgetto": "Per project",
  "assessments.progetto.config.perWp": "Per work package (application)",
  "assessments.progetto.config.interoProgetto": "Whole project",
  "assessments.progetto.config.ogniWp": "Each work package (application)",
  "assessments.progetto.config.ambitoHint":
    "Request and impact: the rules of the request process. Project and work package: the rules of the project and work package processes.",
  "assessments.progetto.regole.soloWp": "Only for work packages with",
  "assessments.progetto.regole.open_reviewWp": "open the review “{name}” (only for work packages with {condition})",
} satisfies Translation<typeof it>;

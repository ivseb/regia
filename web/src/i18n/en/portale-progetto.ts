// The project in the portal's request detail: state, plan phase, progress, next milestone, latest status report
// and who coordinates.
import type { Translation } from "../types";
import type it from "../it/portale-progetto";

export default {
  "portale.progetto.title": "The project",
  "portale.progetto.project": "Project",
  "portale.progetto.state": "State",
  "portale.progetto.phase": "Plan phase",
  "portale.progetto.phaseOf": "{name}, {n} of {total}",
  "portale.progetto.phaseDone": "Plan completed",
  "portale.progetto.progress": "Progress",
  "portale.progetto.percent": "{pct}%",
  "portale.progetto.noPlan": "The plan is still to be defined",
  "portale.progetto.milestone": "Next milestone",
  "portale.progetto.milestoneOn": "{title}, {date}",
  "portale.progetto.report": "Latest status report",
  "portale.progetto.reportAt": "{rag}, as of {date}",
  "portale.progetto.who": "Coordinated by",
  "portale.progetto.whoRole": "{name} ({role})",
} satisfies Translation<typeof it>;

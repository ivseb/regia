// Traduzione inglese di it/projects-intake.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/projects-intake";

export default {
  "projects.overviewBudget.emptyProject":
    "This project has no budget yet: create it in Finance from its request, and pick the node it draws from there.",
  "projects.milestonesTable.openPlan": "Open the Plan",
  "projects.planMode.lockedEpic": "The delivery mode cannot be changed: the epic is already on the team board.",
  "projects.planMode.lockedActivities": "The delivery mode cannot be changed: the work package already has activities.",
  "projects.requestProject.cancelled.born": "Project {key} of this request was cancelled.",

  "projects.requestProject.born": "Project {key} was created from this request",
  "projects.requestProject.openProject": "Open the project",

  "projects.statusReports.ask": "Ask {names} for an update",
  "projects.statusReports.askHint": "They get a notice and find it in their To do: they write the report.",
  "projects.statusReports.note": "Note for the PM (optional)",
  "projects.statusReports.notePlaceholder": "For example: needed for Thursday's committee",
  "projects.statusReports.send": "Send the notice to {names}",
  "projects.statusReports.sending": "Sending…",
  "projects.statusReports.cancel": "Cancel",
  "projects.statusReports.sent": "Notice sent to {names}.",
  "projects.statusReports.noneSentProject": "No status report submitted for this project.",
  "projects.statusReports.notify": "{actor} asks you to update the status report of {key}{quote}",

  "projects.incoming.incoming": {
    one: "Incoming: 1 {name} to accept",
    other: "Incoming: {count} {name}s to accept",
  },
  "projects.incoming.openOne": "Open {key}",
  "projects.incoming.openAll": "See them in the backlog",
} satisfies Translation<typeof it>;

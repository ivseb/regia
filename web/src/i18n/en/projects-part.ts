// Traduzione inglese di it/projects-part.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/projects-part";

export default {
  "projects.parte.who.title": "Who follows this part",
  "projects.parte.who.none": "Nobody",
  "projects.parte.who.appoint": "Appoint: {role}",
  "projects.parte.who.toAccept":
    "The area has not accepted this part yet. When it does, the team lead appoints who follows it.",
  "projects.parte.who.can":
    "Whoever follows the part plans it: activities, milestones and cost estimate. The rest of the project stays with whoever coordinates it.",
  "projects.parte.money.title": "Accounts of the part",
  "projects.parte.money.estimate": "Cost estimate",
  "projects.parte.money.estimateHelp":
    "Written by whoever follows the part. It counts in the planned cost of the project.",
  "projects.parte.money.fromArea":
    "It comes from the estimate made on the request: write it here to confirm or correct it.",
  "projects.parte.money.budget": "Budget share",
  "projects.parte.money.budgetHelp": "Assigned by whoever coordinates the project, within the approved budget.",
  "projects.parte.money.noBudget": "Not assigned yet",
  "projects.parte.money.actual": "Spent",
  "projects.parte.money.committed": "plus {amount} committed",
  "projects.parte.money.left": "Left",
  "projects.parte.money.over": "Over the share by {amount}",
  "projects.parte.money.unit": "euro",
  "projects.parte.ms.title": "Milestones of the part",
  "projects.parte.ms.none":
    "No milestones. Whoever follows the part sets its key dates here: the project shows them among its own.",
  "projects.parte.ms.name": "Milestone name",
  "projects.parte.ms.date": "Date",
  "projects.parte.ms.add": "Add the milestone",
  "projects.parte.sum.title": "Accounts of the parts",
  "projects.parte.sum.part": "Part",
  "projects.parte.sum.who": "Followed by",
  "projects.parte.sum.estimate": "Estimate",
  "projects.parte.sum.budget": "Share",
  "projects.parte.sum.actual": "Spent",
  "projects.parte.sum.accepted": "Accepted",
  "projects.parte.sum.yes": "Yes",
  "projects.parte.sum.no": "Not yet",
  "projects.parte.sum.total": "Total",
  "projects.parte.sum.assigned": "Shares assigned: {assigned} out of {approved} of approved budget.",
  "projects.parte.sum.assignedNoBudget": "Shares assigned: {assigned}. The project has no approved budget yet.",
  "projects.parte.sum.toAccept":
    "Parts still to be accepted: {count}. The project starts when every area has accepted its own.",
  "projects.parte.sum.toAcceptStarted":
    "Parts still to be accepted: {count}. The project has already started: involve the missing areas, their work does not begin until they accept.",
  "projects.parte.sum.teamOnly": "{team} (nobody appointed)",
} satisfies Translation<typeof it>;

// The part of the project: the work package as the tool of whoever follows it. Who follows the part, its accounts
// (cost estimate, budget share, spent), its milestones, and the overview of the parts on the project page.
import type { Translation } from "../types";
import type it from "../it/progetti-parte";

export default {
  "progetti.parte.who.title": "Who follows this part",
  "progetti.parte.who.none": "Nobody",
  "progetti.parte.who.appoint": "Appoint: {role}",
  "progetti.parte.who.toAccept":
    "The area has not accepted this part yet. When it does, the team lead appoints who follows it.",
  "progetti.parte.who.can":
    "Whoever follows the part plans it: activities, milestones and cost estimate. The rest of the project stays with whoever coordinates it.",
  "progetti.parte.money.title": "Accounts of the part",
  "progetti.parte.money.estimate": "Cost estimate",
  "progetti.parte.money.estimateHelp":
    "Written by whoever follows the part. It counts in the planned cost of the project.",
  "progetti.parte.money.fromArea":
    "It comes from the estimate made on the request: write it here to confirm or correct it.",
  "progetti.parte.money.budget": "Budget share",
  "progetti.parte.money.budgetHelp": "Assigned by whoever coordinates the project, within the approved budget.",
  "progetti.parte.money.noBudget": "Not assigned yet",
  "progetti.parte.money.actual": "Spent",
  "progetti.parte.money.committed": "plus {amount} committed",
  "progetti.parte.money.left": "Left",
  "progetti.parte.money.over": "Over the share by {amount}",
  "progetti.parte.money.unit": "euro",
  "progetti.parte.ms.title": "Milestones of the part",
  "progetti.parte.ms.none":
    "No milestones. Whoever follows the part sets its key dates here: the project shows them among its own.",
  "progetti.parte.ms.name": "Milestone name",
  "progetti.parte.ms.date": "Date",
  "progetti.parte.ms.add": "Add the milestone",
  "progetti.parte.sum.title": "Accounts of the parts",
  "progetti.parte.sum.part": "Part",
  "progetti.parte.sum.who": "Followed by",
  "progetti.parte.sum.estimate": "Estimate",
  "progetti.parte.sum.budget": "Share",
  "progetti.parte.sum.actual": "Spent",
  "progetti.parte.sum.accepted": "Accepted",
  "progetti.parte.sum.yes": "Yes",
  "progetti.parte.sum.no": "Not yet",
  "progetti.parte.sum.total": "Total",
  "progetti.parte.sum.assigned": "Shares assigned: {assigned} out of {approved} of approved budget.",
  "progetti.parte.sum.assignedNoBudget": "Shares assigned: {assigned}. The project has no approved budget yet.",
  "progetti.parte.sum.toAccept":
    "Parts still to be accepted: {count}. The project starts when every area has accepted its own.",
  "progetti.parte.sum.toAcceptStarted":
    "Parts still to be accepted: {count}. The project has already started: involve the missing areas, their work does not begin until they accept.",
  "progetti.parte.sum.teamOnly": "{team} (nobody appointed)",
} satisfies Translation<typeof it>;

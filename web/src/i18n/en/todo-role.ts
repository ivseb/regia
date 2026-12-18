// Traduzione inglese di it/todo-role.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/todo-role";

export default {
  "todo.ruolo.title": "In Regia you are: {roles}",
  "todo.ruolo.noneTitle": "You don't have a role in the processes yet",
  "todo.ruolo.none":
    "Below you find what is assigned to you. Once you get a role, for example in a team or on a request, this is where you'll see where to start.",
  "todo.ruolo.tour": "First time here?",

  "todo.ruolo.admin.name": "Administrator",
  "todo.ruolo.admin.next":
    "Set up the organization starting from “Start here”. When a step is stuck you can act as administrator, with a reason.",
  "todo.ruolo.admin.link": "Open settings",

  "todo.ruolo.demand.name": "Demand manager",
  "todo.ruolo.demand.next": "Move requests forward: open reviews and impacts and prepare the decision.",
  "todo.ruolo.demand.link": "Open requests",

  "todo.ruolo.decider.name": "Sponsor",
  "todo.ruolo.decider.next": "Decide the approvals waiting for you.",
  "todo.ruolo.decider.link": "Open approvals",

  "todo.ruolo.pm.name": "Project manager",
  "todo.ruolo.pm.next": "Start from your projects: plan, work packages and status reports.",
  "todo.ruolo.pm.link": "Open projects",

  "todo.ruolo.team.name": "Team",
  "todo.ruolo.team.named": "Team {teams}",
  "todo.ruolo.team.next": "Accept your team's impacts and move the stories forward on the board.",
  "todo.ruolo.team.link": "Open the board",

  "todo.ruolo.finance.name": "Finance",
  "todo.ruolo.finance.next": "Check the budget and costs of requests and projects.",
  "todo.ruolo.finance.link": "Open budget and costs",

  "todo.ruolo.assurance.name": "Reviewer",
  "todo.ruolo.assurance.next": "Fill in and examine the reviews assigned to your group.",
  "todo.ruolo.assurance.link": "Open reviews",

  "todo.ruolo.release.name": "Release manager",
  "todo.ruolo.release.next": "Plan releases, link their items and generate the certification.",
  "todo.ruolo.release.link": "Open releases",
  "todo.ruolo.requester.name": "Requester",
  "todo.ruolo.requester.next": "Open a request and follow it until the decision.",
  "todo.ruolo.requester.link": "New request",
} satisfies Translation<typeof it>;

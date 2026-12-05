import type { Translation } from "../types";
import type it from "../it/dafare-ruolo";

export default {
  "dafare.ruolo.title": "In Regia you are: {roles}",
  "dafare.ruolo.noneTitle": "You don't have a role in the processes yet",
  "dafare.ruolo.none": "Below you find what is assigned to you. Once you get a role, for example in a team or on a request, this is where you'll see where to start.",
  "dafare.ruolo.tour": "First time here?",

  "dafare.ruolo.admin.name": "Administrator",
  "dafare.ruolo.admin.next": "Set up the organization starting from “Start here”. When a step is stuck you can act as administrator, with a reason.",
  "dafare.ruolo.admin.link": "Open settings",

  "dafare.ruolo.demand.name": "Demand manager",
  "dafare.ruolo.demand.next": "Move requests forward: open reviews and impacts and prepare the decision.",
  "dafare.ruolo.demand.link": "Open requests",

  "dafare.ruolo.decider.name": "Sponsor",
  "dafare.ruolo.decider.next": "Decide the approvals waiting for you: they are below, under “Decisions”.",
  "dafare.ruolo.decider.link": "Open approvals",

  "dafare.ruolo.pm.name": "Project manager",
  "dafare.ruolo.pm.next": "Start from your projects: plan, work packages and status reports.",
  "dafare.ruolo.pm.link": "Open projects",

  "dafare.ruolo.team.name": "Team",
  "dafare.ruolo.team.named": "Team {teams}",
  "dafare.ruolo.team.next": "Accept your team's impacts and move the stories forward on the board.",
  "dafare.ruolo.team.link": "Open the board",

  "dafare.ruolo.finance.name": "Finance",
  "dafare.ruolo.finance.next": "Check the budget and costs of requests and projects.",
  "dafare.ruolo.finance.link": "Open budget and costs",

  "dafare.ruolo.assurance.name": "Reviewer",
  "dafare.ruolo.assurance.next": "Fill in and examine the reviews assigned to your group.",
  "dafare.ruolo.assurance.link": "Open reviews",

  "dafare.ruolo.release.name": "Release manager",
  "dafare.ruolo.release.next": "Plan releases, link their items and generate the certification.",
  "dafare.ruolo.release.link": "Open releases",
  "dafare.ruolo.requester.name": "Requester",
  "dafare.ruolo.requester.next": "Open a request and follow it until the decision.",
  "dafare.ruolo.requester.link": "New request",
} satisfies Translation<typeof it>;

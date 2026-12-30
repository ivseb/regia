// Traduzione inglese di it/change-process.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/change-process";

export default {
  "change.tab": "Change",
  "change.open": "Open the change",
  "change.facts": "The change",
  "change.number": "Number",
  "change.rollbackPlan": "Rollback strategy",
  "change.externalNumber":
    "The number {number} was typed by hand or comes from another system. In Regia the change is called {key}: here you fill in the window and the plan and ask for authorization, which counts for the release gate.",
  "change.plan.title": "Window and plan",
  "change.plan.noWindow": "The intervention window is not set yet.",
  "change.plan.noRollback": "The rollback strategy is not written yet.",
  "change.plan.fill": "Set window and plan",
  "change.plan.edit": "Edit window and plan",
  "change.plan.help":
    "When the intervention starts and ends, with day and time, and how to go back if it goes wrong. They are needed before asking for authorization.",
  "change.plan.start": "Window start",
  "change.plan.end": "Window end",
  "change.plan.rollback": "How to go back (rollback strategy)",
  "change.plan.save": "Save",
  "change.plan.cancel": "Cancel",
  "change.plan.whoCan":
    "The window and the plan are written by whoever follows the change: {who}. Otherwise whoever plans releases (Release manager role) or whoever administers Regia can do it.",
  "change.plan.nobody":
    "The window and the plan are written by whoever plans releases (Release manager role) or whoever administers Regia: nobody has a role on this change yet.",
  "change.plan.closed":
    'To write it the change has to go back to "Registrato": that happens when whoever asked for the authorization withdraws the request.',
  "change.observation": "Observation",
  "change.observationUntil": "until {date}",
  "change.outcome": "Outcome",
  "change.authorization": "Authorization",
  "change.releases": "Linked releases",
  "change.noReleases": "No linked release.",
  "change.openCertification": "Open the certification",
  "change.checks": "Post-release checks",
  "change.checksSummary": "{open} without outcome · {failed} negative",
  "change.checksHandedOver": {
    one: "The change is “{state}” but 1 check has no outcome.",
    other: "The change is “{state}” but {count} checks have no outcome.",
  },
  "change.checkOutcome": "Check outcome: {item}",
  "change.checkNote": "Check note: {item}",
  "change.checkSave": "Record",
  "change.outcome.todo": "To do",
  "change.outcome.ok": "Ok",
  "change.outcome.ko": "Negative",
  "change.outcome.not_applicable": "Not applicable",
} satisfies Translation<typeof it>;

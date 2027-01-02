// Traduzione inglese di it/todo-stalled.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/todo-stalled";

export default {
  "todo.stuckOnes.where": "You will find them below, under “{section}”.",
  "todo.stuckOnes.quiet": {
    one: "One meeting window published, no bookings.",
    other: "{count} meeting windows published, no bookings.",
  },
  "todo.stuckOnes.quietLink": "Open Boards and meetings",
  "todo.stuckOnes.releases": { one: "One planned release.", other: "{count} planned releases." },
  "todo.stuckOnes.releasesLate": {
    one: "One is past its planned date.",
    other: "{count} are past their planned date.",
  },
  "todo.stuckOnes.releasesLink": "Open the releases",
  "todo.stuckOnes.decide": { one: "One thing to decide in DevSecOps", other: "{count} things to decide in DevSecOps" },
  "todo.stuckOnes.decideIn": { one: "in one product.", other: "in {count} products." },
  "todo.stuckOnes.decideLink": "Open the overview",
  "todo.stuckOnes.workTitle": "Your work today",
  "todo.stuckOnes.summaryWork": { one: "You have one open work item.", other: "You have {count} open work items." },
  "todo.empty.titleWork": "You have open work.",
  "todo.stuckOnes.stalled.title": "Your stalled projects",
  "todo.stuckOnes.stalled.hint":
    "Open approvals on the projects you manage (what is awaited, for how long and who must decide) and gates that are ready but nobody has requested yet.",
  "todo.stuckOnes.stalled.what": "Waiting for approval: {stage}",
  "todo.stuckOnes.stalled.open": "Open",
  "todo.stuckOnes.stalled.toAsk":
    'The "{phase}" gate can be requested and nobody has requested it yet: the project does not move on until you do.',
  "todo.stuckOnes.stalled.toCheck":
    "Gate “{phase}” is no longer waiting for anything: open the project and press “Check now” in the plan.",
  "todo.stuckOnes.stalled.openPlan": "Open the project",
  "todo.s.kind.test_cycle": "Open test cycle",
  "todo.s.cycleGroup": {
    one: "{count} case to run, assigned to {who}",
    other: "{count} cases to run, assigned to {who}",
  },
  "todo.s.cycleNobody": {
    one: "{count} case to run, not assigned yet",
    other: "{count} cases to run, not assigned yet",
  },
  "todo.s.openCycle": "Open the cycle",
} satisfies Translation<typeof it>;

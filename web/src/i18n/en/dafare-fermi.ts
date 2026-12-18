import type { Translation } from "../types";
import type it from "../it/dafare-fermi";

export default {
  "dafare.fermi.where": "You will find them below, under “{section}”.",
  "dafare.fermi.quiet": {
    one: "One meeting window published, no bookings.",
    other: "{count} meeting windows published, no bookings.",
  },
  "dafare.fermi.quietLink": "Open Boards and meetings",
  "dafare.fermi.releases": { one: "One planned release.", other: "{count} planned releases." },
  "dafare.fermi.releasesLate": { one: "One is past its planned date.", other: "{count} are past their planned date." },
  "dafare.fermi.releasesLink": "Open the releases",
  "dafare.fermi.decide": { one: "One thing to decide in DevSecOps", other: "{count} things to decide in DevSecOps" },
  "dafare.fermi.decideIn": { one: "in one product.", other: "in {count} products." },
  "dafare.fermi.decideLink": "Open the overview",
  "dafare.fermi.workTitle": "Your work today",
  "dafare.fermi.summaryWork": { one: "You have one open work item.", other: "You have {count} open work items." },
  "dafare.empty.titleWork": "You have open work.",
  "dafare.fermi.stalled.title": "Your stalled projects",
  "dafare.fermi.stalled.hint":
    "Open approvals on the projects you manage (what is awaited, for how long and who must decide) and gates that are ready but nobody has requested yet.",
  "dafare.fermi.stalled.what": "Waiting for approval: {stage}",
  "dafare.fermi.stalled.open": "Open",
  "dafare.fermi.stalled.toAsk":
    'The "{phase}" gate can be requested and nobody has requested it yet: the project does not move on until you do.',
  "dafare.fermi.stalled.openPlan": "Open the project",
  "dafare.s.kind.test_cycle": "Open test cycle",
  "dafare.s.cycleGroup": {
    one: "{count} case to run, assigned to {who}",
    other: "{count} cases to run, assigned to {who}",
  },
  "dafare.s.cycleNobody": {
    one: "{count} case to run, not assigned yet",
    other: "{count} cases to run, not assigned yet",
  },
  "dafare.s.openCycle": "Open the cycle",
} satisfies Translation<typeof it>;

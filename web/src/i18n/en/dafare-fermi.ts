import type { Translation } from "../types";
import type it from "../it/dafare-fermi";

export default {
  "dafare.fermi.where": "You will find them below, under “{section}”.",
  "dafare.fermi.quiet": { one: "One meeting window published, no bookings.", other: "{count} meeting windows published, no bookings." },
  "dafare.fermi.quietLink": "Open Governance",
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
  "dafare.fermi.stalled.hint": "Open approvals on the projects you manage: what is being waited for, since when and who has to decide. Not your work, but they hold the project up.",
  "dafare.fermi.stalled.what": "Waiting for approval: {stage}",
  "dafare.fermi.stalled.open": "Open",
  "dafare.s.kind.test_cycle": "Test cycle of your group",
  "dafare.s.cycleGroup": { one: "{count} case to run, assigned to {who}", other: "{count} cases to run, assigned to {who}" },
  "dafare.s.openCycle": "Open the cycle",
} satisfies Translation<typeof it>;

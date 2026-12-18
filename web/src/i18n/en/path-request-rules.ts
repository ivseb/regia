// Traduzione inglese di it/path-request-rules.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/path-request-rules";

export default {
  "path.hint.outsideAccount": {
    one: "{count} optional or unneeded stop is not in the count",
    other: "{count} optional or unneeded stops are not in the count",
  },
  "path.requestRules.expert": "How the rules are written",
  "path.requestRules.expertHint": "For whoever configures processes: the conditions with the data names.",
  "path.requestRules.expertLine": "{rule}: {when}",

  "path.requestImpacts.add": "Involve a team: add an impact",
  "path.requestImpacts.addHint":
    "Choose the application to change: the team that looks after it gets the impact to estimate.",
} satisfies Translation<typeof it>;

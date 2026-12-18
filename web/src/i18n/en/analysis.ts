// Traduzione inglese di it/analysis.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/analysis";

export default {
  "analysis.pendingHelp":
    "To complete the analysis, open each area awaiting a decision and select “Update analysis”. Choose between a delivery change, a check or exclusion. Estimate delivery changes only.",
  "analysis.chooseAction": "Review impact",
  "analysis.fromHint":
    "Includes applications under review as well as confirmed changes. The request is linked automatically.",
  "analysis.fromRequest": "Create diagram from affected areas",
  "analysis.variant": "Proposal",
  "analysis.whyEdit": "No work package. Explain the decision or the checks needed.",
  "analysis.seeMap": "Explore dependencies",
  "analysis.mismatch": "Different work package estimate. Check the plan and inherited cost before confirming.",
  "analysis.legacy": "Existing work package · review scope with the PM",
  "analysis.outside":
    "Outside the plan. Review dependencies before excluding work. Saving clears estimates and planned dates.",
  "analysis.checks": "Open requirements and checks",
  "analysis.why": "Reason or check required",
  "analysis.decide": "Assessments and checks stay on the request. Only delivery work creates work packages.",
  "analysis.verify": "Verification only",
  "analysis.pending": "To assess",
  "analysis.none": "Out of plan · no work",
  "analysis.change.application": "Application",
  "analysis.change.changeKind": "Kind of change",

  "analysis.plan.tab": "Impacts over time",
  "analysis.plan.path": "demand / {key} / impacts over time",
  "analysis.plan.analysisLink": "Impacts over time",
} satisfies Translation<typeof it>;

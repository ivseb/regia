// Traduzione inglese di it/ai-submit-analysis.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/ai-submit-analysis";

export default {
  "ai.cfg.submitTitle": "Analysis on submission of requests",
  "ai.cfg.submit": "Analyse every request as soon as it is submitted",
  "ai.cfg.submitHelp":
    "After submission (from the portal or internally) Regia proposes in the background the risk category, among the values of the request's «categoria_rischio» list field, and the impacted applications. Each request costs one fast and one deep call; an AI error never stops the submission. Whoever analyses the request decides, never the requester.",
  "ai.intake.title": "Analysis on submission",
  "ai.intake.running": "Regia is analysing the request just submitted…",
  "ai.intake.riskLabel": "Proposal for {field}",
  "ai.intake.accept": "Accept",
  "ai.intake.discard": "Discard",
  "ai.intake.acceptRisk": "Accept {value} as {field}",
  "ai.intake.discardRisk": "Discard {value} as {field}",
  "ai.intake.accepted": "Accepted: the value is in the request's field.",
  "ai.intake.discarded": "Discarded.",
  "ai.intake.current": "Current value: {value}.",
  "ai.intake.riskNone": "No suitable risk category among the configured ones.",
  "ai.intake.riskNoField": "No risk category proposed: the request has no «categoria_rischio» list field.",
  "ai.intake.riskSet": "The risk category was already set in the request.",
  "ai.intake.riskError": "Risk category not proposed: {reason}.",
  "ai.intake.impacts": {
    one: "One application proposed on submission to decide: you find it in the proposed impacts below.",
    other: "{count} applications proposed on submission to decide: you find them in the proposed impacts below.",
  },
  "ai.intake.impactsNone": "No application to propose on submission.",
  "ai.intake.impactsDecided": "The applications proposed on submission have already been decided.",
  "ai.intake.impactsOff": "Impacts not proposed: the Architecture module is off.",
  "ai.intake.impactsError": "Impacts not proposed: {reason}.",
  "ai.intake.reason.budget": "AI budget exhausted",
  "ai.intake.reason.model": "the feature has no model",
  "ai.intake.reason.other": "provider error ({code})",
  "ai.intake.goImpacts": "Go to the proposed impacts",
  "ai.intake.badge": "On submission",
  "ai.intake.badgeTitle": "Proposed by the analysis on submission of the request",
  "ai.triage.risk": "Proposed risk category",
  "ai.triage.discard": "Discard",
  "ai.triage.discardField": "Discard {name}: {value}",
  "ai.triage.discarded": "Discarded",
  "ai.triage.afterSave":
    "After saving, Regia also proposes the impacted applications: whoever analyses the request finds them in the request's Analysis tab.",
} satisfies Translation<typeof it>;

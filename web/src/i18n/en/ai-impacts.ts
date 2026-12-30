// Traduzione inglese di it/ai-impacts.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/ai-impacts";

export default {
  "ai.feature.impacts": "Impacts from the request",
  "ai.feature.impacts.d":
    "Impacted applications proposed from the request text, the cited assets, the catalogue with capabilities and the impacts of similar requests, with reason, confidence and source.",
  "ai.feature.impacts_backtest": "Impact test on past requests",
  "ai.impacts.title": "Impacts proposed by the AI",
  "ai.impacts.propose": "Propose the impacts",
  "ai.impacts.again": "Propose again",
  "ai.impacts.help":
    "The AI reads the request, the cited assets, the application catalogue with capabilities and the impacts of similar requests, and proposes up to eight impacted applications. Nothing is created until you choose.",
  "ai.impacts.working": "Reading the request and the catalogue…",
  "ai.impacts.result": "{n} applications proposed: tick the ones to impact; the type of change can be changed.",
  "ai.impacts.nothing": "No new applications to propose.",
  "ai.impacts.read": "Read: {assets} cited assets, {catalog} catalogue applications, {similar} similar requests.",
  "ai.impacts.skipped":
    "{n} dropped by Regia (non-existent, already impacted or with dependencies as the only reason).",
  "ai.impacts.noTeam": "no team",
  "ai.impacts.sources": "Sources:",
  "ai.impacts.source.text": "request text",
  "ai.impacts.source.asset": "cited asset",
  "ai.impacts.source.catalog": "catalogue",
  "ai.impacts.source.similar": "similar requests",
  "ai.impacts.source.dependencies": "dependencies",
  "ai.impacts.source.discovery": "what came out of Discovery",
  "ai.impacts.confidence.high": "high confidence",
  "ai.impacts.confidence.medium": "medium confidence",
  "ai.impacts.confidence.low": "low confidence",
  "ai.impacts.kind": "Type of change on {app}",
  "ai.impacts.changes.title": "What changes",
  "ai.impacts.changes.ask": "Summarise the changes to make",
  "ai.impacts.changes.askNamed": "Summarise the changes to make to {app}",
  "ai.impacts.changes.again": "Rewrite",
  "ai.impacts.changes.againNamed": "Rewrite the changes to make to {app}",
  "ai.impacts.changes.edit": "Edit",
  "ai.impacts.changes.editNamed": "Edit what changes in {app}",
  "ai.impacts.changes.working": "Reading the request…",
  "ai.impacts.changes.silent": "The request does not say enough to list the changes: you can write them yourself.",
  "ai.impacts.changes.save": "Save",
  "ai.impacts.changes.cancel": "Cancel",
  "ai.impacts.create": "Create the selected impacts ({n})",
  "ai.impacts.discard": "Discard",
  "ai.impacts.note":
    "The impacts are created like the ones opened by hand: the application's owner team, initial stage, estimate to do.",
  "ai.impacts.created": "Created {n} impacts:",
  "ai.impacts.discarded": "{n} proposals discarded.",
  "ai.impacts.failed": "Impact on {app} not created: {error}",
} satisfies Translation<typeof it>;

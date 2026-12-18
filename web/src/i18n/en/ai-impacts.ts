// Traduzione inglese di it/ai-impacts.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/ai-impacts";

export default {
  "ai.feature.impatti": "Impacts from the request",
  "ai.feature.impatti.d":
    "Impacted applications proposed from the request text, the cited assets, the catalogue with capabilities and the impacts of similar requests, with reason, confidence and source.",
  "ai.feature.impatti_prova": "Impact test on past requests",
  "ai.impatti.title": "Impacts proposed by the AI",
  "ai.impatti.propose": "Propose the impacts",
  "ai.impatti.again": "Propose again",
  "ai.impatti.help":
    "The AI reads the request, the cited assets, the application catalogue with capabilities and the impacts of similar requests, and proposes up to eight impacted applications. Nothing is created until you choose.",
  "ai.impatti.working": "Reading the request and the catalogue…",
  "ai.impatti.result": "{n} applications proposed: tick the ones to impact; the type of change can be changed.",
  "ai.impatti.nothing": "No new applications to propose.",
  "ai.impatti.read": "Read: {assets} cited assets, {catalog} catalogue applications, {similar} similar requests.",
  "ai.impatti.skipped":
    "{n} dropped by Regia (non-existent, already impacted or with dependencies as the only reason).",
  "ai.impatti.noTeam": "no team",
  "ai.impatti.sources": "Sources:",
  "ai.impatti.source.testo": "request text",
  "ai.impatti.source.asset": "cited asset",
  "ai.impatti.source.catalogo": "catalogue",
  "ai.impatti.source.simili": "similar requests",
  "ai.impatti.source.dipendenze": "dependencies",
  "ai.impatti.confidence.alta": "high confidence",
  "ai.impatti.confidence.media": "medium confidence",
  "ai.impatti.confidence.bassa": "low confidence",
  "ai.impatti.kind": "Type of change on {app}",
  "ai.impatti.create": "Create the selected impacts ({n})",
  "ai.impatti.discard": "Discard",
  "ai.impatti.note":
    "The impacts are created like the ones opened by hand: the application's owner team, initial stage, estimate to do.",
  "ai.impatti.created": "Created {n} impacts:",
  "ai.impatti.discarded": "{n} proposals discarded.",
  "ai.impatti.failed": "Impact on {app} not created: {error}",
} satisfies Translation<typeof it>;

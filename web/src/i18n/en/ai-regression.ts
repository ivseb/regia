// Traduzione inglese di it/ai-regression.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/ai-regression";

export default {
  "ai.feature.regression": "Risk-based regression",
  "ai.feature.regression.d":
    "Orders and explains in one line the cases Regia proposes for the regression of a test cycle. Without AI the proposal is still there.",
  "ai.regression.title": "Risk-based regression",
  "ai.regression.propose": "Propose the regression",
  "ai.regression.again": "Recalculate",
  "ai.regression.help":
    "Regia looks for the cases tied to what changes in this version: items with commits, files shared with past work, recent failures, open bugs and dependent applications. Nothing is added until you choose.",
  "ai.regression.helpAI":
    "Regia looks for the cases tied to what changes in this version: items with commits, files shared with past work, recent failures, open bugs and dependent applications; the AI orders them and explains each one. Nothing is added until you choose.",
  "ai.regression.noApplication": "Set the cycle's application to propose the regression: it tells what has changed.",
  "ai.regression.working": "Looking at what changed and which cases verify it…",
  "ai.regression.nothing": "No cases to propose.",
  "ai.regression.result": "{n} cases proposed.",
  "ai.regression.basis": "Changed items: {changed}; changed files: {files}; dependent applications: {dependents}.",
  "ai.regression.window.release": "{service}: {n} commits in the window of the release with this version.",
  "ai.regression.window.unreleased": "{service}: {n} commits since the last production release.",
  "ai.regression.noServices": "No service linked to the application: only failures, bugs and dependencies count.",
  "ai.regression.aiError": "The AI did not answer: order and reasons are the ones Regia calculated.",
  "ai.regression.byAI": "Order and first line from the AI; below, the reasons Regia calculated.",
  "ai.regression.pickAll": "Select all",
  "ai.regression.pickNone": "Deselect all",
  "ai.regression.pick": 'Choose {key} "{title}"',
  "ai.regression.score": "risk {n}",
  "ai.regression.more": "(and {n} more)",
  "ai.regression.reason.changed": 'Verifies {ref} "{title}", changed in this version',
  "ai.regression.reason.files": "Verifies work that touched files changed now: {path}",
  "ai.regression.reason.failed": "Failed or blocked in the last run ({date})",
  "ai.regression.reason.bugs": 'Verifies the open bug {ref} "{title}"',
  "ai.regression.reason.dependent": "Dependent application: {title} ({via})",
  "ai.regression.reason.application": "Case of the application {title}",
  "ai.regression.add": "Add to the cycle ({n})",
  "ai.regression.discard": "Discard",
  "ai.regression.added": "Added {n} cases to the cycle: {keys}.",
  "ai.regression.discarded": "{n} proposals discarded.",
  "ai.regression.failed": "{key} not added: {error}",
} satisfies Translation<typeof it>;

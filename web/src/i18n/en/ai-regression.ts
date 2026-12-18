// Traduzione inglese di it/ai-regression.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/ai-regression";

export default {
  "ai.feature.regressione": "Risk-based regression",
  "ai.feature.regressione.d":
    "Orders and explains in one line the cases Regia proposes for the regression of a test cycle. Without AI the proposal is still there.",
  "ai.regressione.title": "Risk-based regression",
  "ai.regressione.propose": "Propose the regression",
  "ai.regressione.again": "Recalculate",
  "ai.regressione.help":
    "Regia looks for the cases tied to what changes in this version: items with commits, files shared with past work, recent failures, open bugs and dependent applications. Nothing is added until you choose.",
  "ai.regressione.helpAI":
    "Regia looks for the cases tied to what changes in this version: items with commits, files shared with past work, recent failures, open bugs and dependent applications; the AI orders them and explains each one. Nothing is added until you choose.",
  "ai.regressione.noApplication": "Set the cycle's application to propose the regression: it tells what has changed.",
  "ai.regressione.working": "Looking at what changed and which cases verify it…",
  "ai.regressione.nothing": "No cases to propose.",
  "ai.regressione.result": "{n} cases proposed.",
  "ai.regressione.basis": "Changed items: {changed}; changed files: {files}; dependent applications: {dependents}.",
  "ai.regressione.window.release": "{service}: {n} commits in the window of the release with this version.",
  "ai.regressione.window.unreleased": "{service}: {n} commits since the last production release.",
  "ai.regressione.noServices": "No service linked to the application: only failures, bugs and dependencies count.",
  "ai.regressione.aiError": "The AI did not answer: order and reasons are the ones Regia calculated.",
  "ai.regressione.byAI": "Order and first line from the AI; below, the reasons Regia calculated.",
  "ai.regressione.pickAll": "Select all",
  "ai.regressione.pickNone": "Deselect all",
  "ai.regressione.pick": 'Choose {key} "{title}"',
  "ai.regressione.score": "risk {n}",
  "ai.regressione.more": "(and {n} more)",
  "ai.regressione.reason.changed": 'Verifies {ref} "{title}", changed in this version',
  "ai.regressione.reason.files": "Verifies work that touched files changed now: {path}",
  "ai.regressione.reason.failed": "Failed or blocked in the last run ({date})",
  "ai.regressione.reason.bugs": 'Verifies the open bug {ref} "{title}"',
  "ai.regressione.reason.dependent": "Dependent application: {title} ({via})",
  "ai.regressione.reason.application": "Case of the application {title}",
  "ai.regressione.add": "Add to the cycle ({n})",
  "ai.regressione.discard": "Discard",
  "ai.regressione.added": "Added {n} cases to the cycle: {keys}.",
  "ai.regressione.discarded": "{n} proposals discarded.",
  "ai.regressione.failed": "{key} not added: {error}",
} satisfies Translation<typeof it>;

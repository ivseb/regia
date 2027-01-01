// Traduzione inglese di it/governance-meetings.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/governance-meetings";

export default {
  "governance.sedute.prior.title": "Decisions already made on this request",
  "governance.sedute.prior.by": "by {name}",
  "governance.sedute.prior.conditions": "Conditions: {text}",
  "governance.sedute.prior.note": "Note: {text}",
  "governance.sedute.budget.total": "Budget under decision: {amount}",
  "governance.sedute.budget.version": "version {version} · {year}",
  "governance.sedute.budget.room": "Available in area {area}: {available} of {allocated}",
  "governance.sedute.budget.roomNoName": "Available in the area: {available} of {allocated}",
  "governance.sedute.budget.exceeds": "The budget is {amount} over what the area has available.",
  "governance.sedute.budget.noNode": "No area pays for this budget.",
  "governance.sedute.conflict.title": "Possible conflict of interest",
  "governance.sedute.conflict.line": "{name} is {role} of this request",
  "governance.sedute.conflict.chair": "{name} is {role} of this request and chairs the committee",
  "governance.sedute.conflict.summary":
    "Possible conflict of interest on {count} items: under each item you see who is involved.",
  "governance.sedute.conflict.compact": "{name} ({role})",
  "governance.sedute.conflict.compactChair": "{name} ({role}, chairs the committee)",
  "governance.sedute.conflict.advice":
    "Whoever has this role would do well to abstain from the decision. Nothing is blocked: the committee decides.",
  "governance.sedute.conflict.confirmText": "{names}: role on the request. Do you want to record the decision anyway?",
  "governance.sedute.conflict.confirm": "Record anyway",
  "governance.sedute.conflict.back": "Go back",
  "governance.sedute.minutes.confirmTitle": "Approve the minutes?",
  "governance.sedute.minutes.confirmText":
    "Once approved, the minutes can no longer be changed: they stay as they are, with their SHA-256 fingerprint to verify them. If something is wrong, fix it first.",
  "governance.sedute.minutes.confirm": "Yes, approve the minutes",
  "governance.sedute.minutes.missing": {
    one: "After this draft {items} was also decided: the text may not include it.",
    other: "After this draft {count} more items were decided: {items}. The text may not include them.",
  },
  "governance.sedute.minutes.regenerateHint": "Rewrites the text with every decision: edits made by hand are lost.",
  "governance.sedute.minutes.undecided": {
    one: "{items} is left without an outcome.",
    other: "{count} items are left without an outcome: {items}.",
  },
  "governance.sedute.minutes.noQuorum": "Quorum is not reached: {present} voters present, {required} required.",
  "governance.sedute.remove.question": "Remove {item} from the agenda?",
  "governance.sedute.remove.confirm": "Yes, remove it",
  "governance.sedute.remove.booked": "The booking is cancelled and {name} receives a notice.",
  "governance.sedute.remove.reason": "Why you are removing it (optional, shown in the notice)",
} satisfies Translation<typeof it>;

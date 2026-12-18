// Traduzione inglese di it/signature-waiting.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/signature-waiting";

export default {
  "signature.chiesta": "Review requested by {name} {when}.",
  "signature.requestedNoName": "Review requested {when}.",
  "signature.scala": "Escalate to…",
  "signature.escalateWho":
    "If they do not reply, ask whoever administers document approvals: they can reassign the step to someone else.",
  "signature.noDeadline": "no deadline",
  "signature.escalateWhoName":
    "If they do not answer, ask {names}, who manage the approvals of documents: they can reassign the step to someone else.",
  "signature.scalaA": "“Escalate to…” moves {approver}'s step to a person you choose.",
  "signature.sec.titolo": "Waiting on others",
  "signature.sec.aiuto":
    "The signatures and approvals you asked for that are waiting on someone, with since when and a button to remind them. They do not count as things to do.",
  "signature.voce.fase": "stage {stage}",
  "signature.voce.chi": "from {who}",
  "signature.voce.nessuno": "nobody can decide right now",
  "signature.voce.open": "Open",
} satisfies Translation<typeof it>;

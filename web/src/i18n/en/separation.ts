// Traduzione inglese di it/separation.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/separation";

export default {
  "separation.byAdmin":
    "This step is not yours: you decide it as administrator. The decision is recorded as such in the history and in the audit log.",
  "separation.byAdmin.requested":
    "You asked for this approval: as administrator you can decide it anyway. The decision is recorded as such in the history and in the audit log.",
  "separation.byAdmin.opened":
    "You opened this request: as an administrator you can still decide it, ex officio. The decision is marked that way in the history and in the audit log.",
  "separation.byAdmin.contributor":
    "You are involved in this work. As an administrator you can override the review. The decision and your reason will appear in the history and audit log.",
  "separation.byAdmin.decided":
    "You already decided another step: as administrator you can decide this one too. The decision is recorded as such in the history and in the audit log.",
  "separation.byAdmin.approve": "Approve as administrator",
  "separation.waits": "The approval “{stage}” is waiting for {who}",
  "separation.you_can": "As administrator you can decide it yourself.",
  "separation.decide": "Decide as administrator",
  "separation.dafare": "You asked for it: you decide it as administrator, with a reason",
  "separation.open": "Open the approval",
  "separation.transfer": "Awaiting approval: {who} decides",
  "separation.transfer.riga": "Transfer",
  "separation.transfer.importo": "To move {amount}",
  "separation.notif.by_admin_approved": "{actor} approved {key} ({stage}) in your place, as administrator: “{reason}”",
  "separation.notif.by_admin_rejected": "{actor} rejected {key} ({stage}) in your place, as administrator: “{reason}”",
  "separation.notif.by_admin_deferred": "{actor} deferred {key} ({stage}) in your place, as administrator: “{reason}”",
  "separation.byAdmin.why": "Why you decide as administrator (stays in the history)",
  "separation.byAdmin.reason": "Why you decide as administrator (read by whoever would have decided)",
  "separation.notYou.contributor":
    "This step requires an independent reviewer. You worked on this phase or belong to the group confirming the work.",
  "separation.notYou.decided":
    "You already decided another step of this approval: this one is decided by the others of the step or their substitute.",
  "separation.notYou.opened": "You opened this request: someone else approves it.",
  "separation.notYou.requested":
    "You asked for this approval: it is decided by the others of the step or their substitute.",
} satisfies Translation<typeof it>;

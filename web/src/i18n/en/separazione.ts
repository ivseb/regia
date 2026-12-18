import type { Translation } from "../types";
import type it from "../it/separazione";

export default {
  "separazione.byAdmin":
    "This step is not yours: you decide it as administrator. The decision is recorded as such in the history and in the audit log.",
  "separazione.byAdmin.requested":
    "You asked for this approval: as administrator you can decide it anyway. The decision is recorded as such in the history and in the audit log.",
  "separazione.byAdmin.contributor":
    "You are involved in this work. As an administrator you can override the review. The decision and your reason will appear in the history and audit log.",
  "separazione.byAdmin.decided":
    "You already decided another step: as administrator you can decide this one too. The decision is recorded as such in the history and in the audit log.",
  "separazione.byAdmin.approve": "Approve as administrator",
  "separazione.aspetta": "The approval “{stage}” is waiting for {who}",
  "separazione.puoi": "As administrator you can decide it yourself.",
  "separazione.decidi": "Decide as administrator",
  "separazione.dafare": "You asked for it: you decide it as administrator, with a reason",
  "separazione.apri": "Open the approval",
  "separazione.trasferimento": "Awaiting approval: {who} decides",
  "separazione.trasferimento.riga": "Transfer",
  "separazione.trasferimento.importo": "To move {amount}",
  "separazione.notif.by_admin_approved": "{actor} approved {key} ({stage}) in your place, as administrator: “{reason}”",
  "separazione.notif.by_admin_rejected": "{actor} rejected {key} ({stage}) in your place, as administrator: “{reason}”",
  "separazione.notif.by_admin_deferred": "{actor} deferred {key} ({stage}) in your place, as administrator: “{reason}”",
  "separazione.byAdmin.why": "Why you decide as administrator (stays in the history)",
  "separazione.byAdmin.reason": "Why you decide as administrator (read by whoever would have decided)",
  "separazione.notYou.contributor":
    "This step requires an independent reviewer. You worked on this phase or belong to the group confirming the work.",
  "separazione.notYou.decided":
    "You already decided another step of this approval: this one is decided by the others of the step or their substitute.",
  "separazione.notYou.requested":
    "You asked for this approval: it is decided by the others of the step or their substitute.",
} satisfies Translation<typeof it>;

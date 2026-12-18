import type { Translation } from "../types";
import type it from "../it/portale-decisioni";

export default {
  "portale.decisioni.project": "Project {key}",
  "portale.decisioni.noProjectStep":
    "You have no decisions pending for this project. New requests will appear in the decisions section of your portal.",
  "portale.azione.fase": "Project {key} is in the {fase} phase.",
  "portale.azione.stato": "Project {key} · {state}",
  "portale.azione.documenti": "Your documents",
  "portale.azione.scrivi": "Write document",
  "portale.azione.ora": "You can start writing your pending documents now.",
  "portale.decisioni.title": "It is your turn to decide",
  "portale.decisioni.what": "What you approve",
  "portale.decisioni.cr.ifApprove":
    "If you approve: the proposed deadline becomes the project's, with a new baseline. The budget does not change with this signature: it is updated with a revision in Finance.",
  "portale.decisioni.cr.ifReject":
    "If you reject: today's deadline and budget stay; your reason stays in the change request's history.",
  "portale.decisioni.amount": "Total amount",
  "portale.decisioni.note": "Note or conditions",
  "portale.decisioni.noteHint":
    "Needed to defer, to reject and to approve with conditions. To simply approve you can leave it empty.",
  "portale.decisioni.approve": "Approve",
  "portale.decisioni.conditions": "Approve with conditions",
  "portale.decisioni.defer": "Defer",
  "portale.decisioni.reject": "Reject",
  "portale.decisioni.inSeduta": "This decision is taken in a meeting, not from here.",
  "portale.decisioni.todo": 'Open "To do"',
  "portale.decisioni.done.approved": 'You approved "{what}".',
  "portale.decisioni.done.approved_with_conditions": 'You approved "{what}" with conditions.',
  "portale.decisioni.done.deferred": 'You deferred "{what}".',
  "portale.decisioni.done.rejected": 'You rejected "{what}".',
  "portale.decisioni.home.title": "To decide",
  "portale.decisioni.home.intro": "These approvals are waiting for you: open them and decide.",
  "portale.decisioni.home.amount": "Amount {amount}",
  "portale.decisioni.home.open": "Open and decide",
  "portale.decisioni.home.openNamed": "Open and decide: {title}",
} satisfies Translation<typeof it>;

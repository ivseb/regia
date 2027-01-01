// Traduzione inglese di it/portal-decisions.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/portal-decisions";

export default {
  "portal.decisioni.project": "Project {key}",
  "portal.decisioni.noProjectStep":
    "You have no decisions pending for this project. New requests will appear in the decisions section of your portal.",
  "portal.azione.fase": "Project {key} is in the {fase} phase.",
  "portal.azione.stato": "Project {key} · {state}",
  "portal.azione.documenti": "Your documents",
  "portal.azione.scrivi": "Write document",
  "portal.azione.ora": "You can start writing your pending documents now.",
  "portal.decisioni.title": "It is your turn to decide",
  "portal.decisioni.what": "What you approve",
  "portal.decisioni.cr.ifApprove":
    "If you approve: the proposed deadline becomes the project's, with a new baseline. The budget does not change with this signature.",
  "portal.decisioni.cr.ifReject":
    "If you reject: today's deadline and budget stay; your reason stays in the change request's history.",
  "portal.decisioni.amount": "Total amount",
  "portal.decisioni.note": "Note or conditions",
  "portal.decisioni.noteHint":
    "Needed to defer, to reject and to approve with conditions. To simply approve you can leave it empty.",
  "portal.decisioni.approve": "Approve",
  "portal.decisioni.conditions": "Approve with conditions",
  "portal.decisioni.defer": "Defer",
  "portal.decisioni.reject": "Reject",
  "portal.decisioni.inMeeting": "This decision is taken in a meeting, not from here.",
  "portal.decisioni.todo": 'Open "To do"',
  "portal.decisioni.done.approved": 'You approved "{what}".',
  "portal.decisioni.done.approved_with_conditions": 'You approved "{what}" with conditions.',
  "portal.decisioni.done.deferred": 'You deferred "{what}".',
  "portal.decisioni.done.rejected": 'You rejected "{what}".',
  "portal.steps.title": "Waiting for you",
  "portal.steps.project": "The project is in “{phase}” and the next step is yours.",
  "portal.steps.return": "The project says it cannot be done this way: decide how to go on.",
  "portal.steps.close": "The project lead proposes to close the project: you decide.",
  "portal.steps.box": "It is your turn",
  "portal.decisioni.home.title": "To decide",
  "portal.decisioni.home.intro": "These approvals are waiting for you: open them and decide.",
  "portal.decisioni.home.amount": "Amount {amount}",
  "portal.decisioni.home.open": "Open and decide",
  "portal.decisioni.home.openNamed": "Open and decide: {title}",
} satisfies Translation<typeof it>;

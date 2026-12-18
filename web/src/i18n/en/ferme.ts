// Approvazioni ferme: l'elenco per chi amministra un iter (internal/engine/approval/stalled.go, pages/ApprovazioniFerme.tsx).
import type { Source } from "../types";

export default {
  "ferme.all": "All",
  "ferme.filters": "Filter by reason",
  "ferme.search": "Search by reference, title or decision maker",
  "ferme.clear": "Clear filters",
  "ferme.noMatch": "No approvals match the filters.",
  "ferme.note": {
    one: "One stuck approval in the flows you administer",
    other: "{count} stuck approvals in the flows you administer",
  },
  "ferme.note.hint": {
    one: "nobody can decide it or it is overdue",
    other: "nobody can decide them or they are overdue",
  },
  "ferme.path": "Approvals",
  "ferme.title": "Stuck approvals",
  "ferme.intro":
    "Open requests of the approval flows you administer: first those nobody can decide, then the overdue ones. From the card you can send a reminder, reassign the step or, if you administer the organization, decide as administrator.",
  "ferme.col.request": "Request",
  "ferme.col.stage": "Phase",
  "ferme.col.waiting": "Who decides now",
  "ferme.col.why": "Status",
  "ferme.col.since": "Waiting for",
  "ferme.why.nobody": "Nobody can decide",
  "ferme.why.overdue": "Overdue",
  "ferme.why.waiting": "Waiting",
  "ferme.nobody.hint":
    "Whoever decided is no longer active, the role is empty, or the only person is the one who asked for the approval.",
  "ferme.requestedBy": "requested by {name}",
  "ferme.due": "due {date}",
  "ferme.noOne": "nobody",
  "ferme.empty": "No open approvals in the flows you administer.",
  "ferme.count": { one: "{count} stuck out of {all} open", other: "{count} stuck out of {all} open" },
} satisfies Source;

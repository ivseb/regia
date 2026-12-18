// Traduzione inglese di it/stalled.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "stalled.all": "All",
  "stalled.filters": "Filter by reason",
  "stalled.search": "Search by reference, title or decision maker",
  "stalled.clear": "Clear filters",
  "stalled.noMatch": "No approvals match the filters.",
  "stalled.note": {
    one: "One stuck approval in the flows you administer",
    other: "{count} stuck approvals in the flows you administer",
  },
  "stalled.note.hint": {
    one: "nobody can decide it or it is overdue",
    other: "nobody can decide them or they are overdue",
  },
  "stalled.path": "Approvals",
  "stalled.title": "Stuck approvals",
  "stalled.intro":
    "Open requests of the approval flows you administer: first those nobody can decide, then the overdue ones. From the card you can send a reminder, reassign the step or, if you administer the organization, decide as administrator.",
  "stalled.col.request": "Request",
  "stalled.col.stage": "Phase",
  "stalled.col.waiting": "Who decides now",
  "stalled.col.why": "Status",
  "stalled.col.since": "Waiting for",
  "stalled.why.nobody": "Nobody can decide",
  "stalled.why.overdue": "Overdue",
  "stalled.why.waiting": "Waiting",
  "stalled.nobody.hint":
    "Whoever decided is no longer active, the role is empty, or the only person is the one who asked for the approval.",
  "stalled.requestedBy": "requested by {name}",
  "stalled.due": "due {date}",
  "stalled.noOne": "nobody",
  "stalled.empty": "No open approvals in the flows you administer.",
  "stalled.count": { one: "{count} stuck out of {all} open", other: "{count} stuck out of {all} open" },
} satisfies Source;

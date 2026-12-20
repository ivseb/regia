// Traduzione inglese di it/reassign.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/reassign";

export default {
  "reassign.open": "Reassign…",
  "reassign.title": "Reassign the step",
  "reassign.intro":
    "Is the step of “{approver}” stuck? Hand it to a specific person: they will decide instead of whoever had it.",
  "reassign.who": "Who do you hand it to?",
  "reassign.reason": "Why are you reassigning it?",
  "reassign.reasonHelp": "Required: it stays in the request history and in the activity log.",
  "reassign.p.inbox":
    "The step leaves the “To do” list of whoever had it and enters the chosen person's; if it is their turn now, they get a notice right away.",
  "reassign.p.history": "The request history keeps who it went from and to, who reassigned it and why.",
  "reassign.p.decisions": "Decisions already taken and the other steps do not change.",
  "reassign.confirm": "Reassign",
  "reassign.cancel": "Cancel",
  "reassign.note": "Reassigned from {from} to {to} on {date} ({by}): “{reason}”",
  "reassign.climbed.unit":
    "Moved up from “{unit}”: nobody there with the role could sign, because they prepared the item, requested the approval or decided another step, themselves or through their substitute.",
  "reassign.climbed.element":
    "Moved up from the item: whoever holds the role on the item could not sign, because they prepared it, requested the approval or decided another step, themselves or through their substitute.",
} satisfies Translation<typeof it>;

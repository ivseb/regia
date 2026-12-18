import type { Translation } from "../types";
import type it from "../it/riassegna";

export default {
  "riassegna.open": "Reassign…",
  "riassegna.title": "Reassign the step",
  "riassegna.intro":
    "Is the step of “{approver}” stuck? Hand it to a specific person: they will decide instead of whoever had it.",
  "riassegna.who": "Who do you hand it to?",
  "riassegna.reason": "Why are you reassigning it?",
  "riassegna.reasonHelp": "Required: it stays in the request history and in the activity log.",
  "riassegna.p.inbox":
    "The step leaves the “To do” list of whoever had it and enters the chosen person's; if it is their turn now, they get a notice right away.",
  "riassegna.p.history": "The request history keeps who it went from and to, who reassigned it and why.",
  "riassegna.p.decisions": "Decisions already taken and the other steps do not change.",
  "riassegna.confirm": "Reassign",
  "riassegna.cancel": "Cancel",
  "riassegna.note": "Reassigned from {from} to {to} on {date} ({by}): “{reason}”",
} satisfies Translation<typeof it>;

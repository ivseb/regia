// Traduzione inglese di it/substitutes-scope.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/substitutes-scope";

export default {
  "substitutes.scope.scopeOther":
    "Decides in place of {name} the approval steps waiting for {name}: requests, budgets, timesheets and the others. They do not chair meetings or vote in place of {name} on boards: for those, change the role in “Boards and meetings”.",
  "substitutes.scope.all.label": "All assignments",
  "substitutes.scope.all.hint":
    "Besides approvals, for the period they hold the assignments given to you in person, on items and on the organization: they see and do what you see and do with them. Never administrator powers or access management.",
  "substitutes.scope.all.hintOther":
    "Besides approvals, for the period they hold the assignments given to {name} in person, on items and on the organization. Never administrator powers or access management.",
} satisfies Translation<typeof it>;

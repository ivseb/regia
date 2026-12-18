// Budget in tranches: the approved budget of a project is released by hand, one amount at a time, by whoever
// governs the budget. The "Released budget" block in the work packages tab, the choice in Configuration →
// Projects and the released amount next to the approved budget.
import type { Translation } from "../types";
import type it from "../it/progetti-tranche";

export default {
  "progetti.tranche.title": "Released budget",
  "progetti.tranche.summary": "{unlocked} released out of {approved} of approved budget.",
  "progetti.tranche.assigned": "Shares assigned to the parts: {assigned}. {room} still to assign.",
  "progetti.tranche.assignedOver":
    "The shares assigned to the parts ({assigned}) exceed the released budget: they stay as they are, but cannot be raised until another tranche is released.",
  "progetti.tranche.allUnlocked": "The whole approved budget is released.",
  "progetti.tranche.none": "No tranche released: until there is one, the parts cannot receive shares.",
  "progetti.tranche.who": "Tranches are released by whoever governs the budget, when they decide to.",
  "progetti.tranche.list": "Released tranches",
  "progetti.tranche.col.date": "Date",
  "progetti.tranche.col.amount": "Amount",
  "progetti.tranche.col.by": "Who",
  "progetti.tranche.col.note": "Note",
  "progetti.tranche.form.title": "Release a tranche",
  "progetti.tranche.form.amount": "Amount",
  "progetti.tranche.form.note": "Note",
  "progetti.tranche.form.noteHelp": "Why now: it stays written next to the tranche.",
  "progetti.tranche.form.room": "{room} still to release.",
  "progetti.tranche.form.submit": "Release",
  "progetti.tranche.form.done": "Tranche released.",
  "progetti.tranche.sumUnlocked":
    "Shares assigned: {assigned} out of {unlocked} of released budget ({approved} approved).",
  "progetti.tranche.budgetHelp": "Assigned by whoever coordinates the project, within the released budget.",
  "progetti.tranche.overview.unlocked": "of which {amount} released",
  "progetti.tranche.setting.label": "Budget in tranches",
  "progetti.tranche.setting.help":
    "The approved budget of a project is not all available from the start: whoever governs the budget releases it one amount at a time, when they decide to, and the shares of the parts stay within what has been released. When off, the whole approved budget is available right away.",
} satisfies Translation<typeof it>;

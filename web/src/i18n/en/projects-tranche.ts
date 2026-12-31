// Traduzione inglese di it/projects-tranche.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/projects-tranche";

export default {
  "projects.tranche.title": "Released budget",
  "projects.tranche.summary": "{unlocked} released out of {approved} of approved budget.",
  "projects.tranche.assigned": "Shares assigned to the parts: {assigned}. {room} still to assign.",
  "projects.tranche.assignedOver":
    "The shares assigned to the parts ({assigned}) exceed the released budget: they stay as they are, but cannot be raised until another tranche is released.",
  "projects.tranche.allUnlocked": "The whole approved budget is released.",
  "projects.tranche.none": "No tranche released: until there is one, the parts cannot receive shares.",
  "projects.tranche.who": "Tranches are released by whoever governs the budget, when they decide to.",
  "projects.tranche.calendar":
    "The money comes in instalments: see and release them in “Project money”, in the overview.",
  "projects.tranche.list": "Released tranches",
  "projects.tranche.col.date": "Date",
  "projects.tranche.col.amount": "Amount",
  "projects.tranche.col.by": "Who",
  "projects.tranche.col.note": "Note",
  "projects.tranche.form.title": "Release a tranche",
  "projects.tranche.form.amount": "Amount",
  "projects.tranche.form.note": "Note",
  "projects.tranche.form.noteHelp": "Why now: it stays written next to the tranche.",
  "projects.tranche.form.room": "{room} still to release.",
  "projects.tranche.form.submit": "Release",
  "projects.tranche.form.done": "Tranche released.",
  "projects.tranche.sumUnlocked":
    "Shares assigned: {assigned} out of {unlocked} of released budget ({approved} approved).",
  "projects.tranche.budgetHelp": "Assigned by whoever coordinates the project, within the released budget.",
  "projects.tranche.overview.unlocked": "of which {amount} released",
  "projects.tranche.setting.label": "Budget in tranches",
  "projects.tranche.setting.help":
    "The approved budget of a project is not all available from the start: whoever governs the budget releases it one amount at a time, when they decide to, and the shares of the parts stay within what has been released. When off, the whole approved budget is available right away.",
} satisfies Translation<typeof it>;

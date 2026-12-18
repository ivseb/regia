// Traduzione inglese di it/work-manageable.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/work-manageable";

export default {
  "work.gestibile.menu.delete": "Delete…",
  "work.gestibile.menu.move": "Move to another team…",
  "work.gestibile.menu.type": "Change type…",
  "work.gestibile.cancel": "Cancel",
  "work.gestibile.due": "Due date",
  "work.gestibile.dueClear": "Remove the due date",
  "work.gestibile.labels": "Labels",
  "work.gestibile.labelRemove": "Remove the label {name}",
  "work.gestibile.labelPlaceholder": "Pick or type a label",
  "work.gestibile.labelAdd": "Add",
  "work.gestibile.whyReporter": "reported it",
  "work.gestibile.whyRole": "has a role",
  "work.gestibile.you": "{name} (you)",
  "work.gestibile.followerRemove": "Remove {name} from followers",
  "work.gestibile.followerRemoveShort": "Remove",
  "work.gestibile.followerAdd": "Add a person",
  "work.gestibile.followerPick": "Pick a person",
  "work.gestibile.deleteTitle": "Delete {key}?",
  "work.gestibile.deleteNotAllowed": "You are not allowed to delete it.",
  "work.gestibile.deleteChildren": {
    one: "It can't be deleted: it has {count} child item. Delete or move it first.",
    other: "It can't be deleted: it has {count} child items. Delete or move them first.",
  },
  "work.gestibile.deleteLogged":
    "It can't be deleted: it has {hours} hours logged, and costs are never lost. Cancel it instead of deleting it.",
  "work.gestibile.deleteBody":
    "«{title}» disappears from the board, the backlog and the lists. The change log keeps who deleted it and when.",
  "work.gestibile.deleteSprint": "It also leaves sprint {sprint}.",
  "work.gestibile.deleteLinks": {
    one: "It has {count} link to other items: the other item stays as it is.",
    other: "It has {count} links to other items: the other items stay as they are.",
  },
  "work.gestibile.deleteGo": "Delete",
  "work.gestibile.moveTitle": "Move {key} to another team?",
  "work.gestibile.moveNone": "There is no other team where you can write and that works with this type.",
  "work.gestibile.moveTo": "To team",
  "work.gestibile.moveKey": "The key of {key} changes: the old one still opens it.",
  "work.gestibile.moveChildren": {
    one: "{count} child item moves with it.",
    other: "{count} child items move with it.",
  },
  "work.gestibile.moveParent": "It leaves {parent}, which stays in the previous team.",
  "work.gestibile.moveSprint": "It leaves sprint {sprint} and goes to the bottom of the new team's backlog.",
  "work.gestibile.movePhase":
    "The phase «{phase}» stays; if the new process doesn't have it, it takes the phase of the same category.",
  "work.gestibile.moveGo": "Move",
  "work.gestibile.typeTitle": "Change the type of {key}?",
  "work.gestibile.typeNone": "There is no other work type to turn it into.",
  "work.gestibile.typeNew": "New type",
  "work.gestibile.typeProcess":
    "It follows the new type's process. The phase stays; if the new process doesn't have it, it takes the one of the same category. The key doesn't change.",
  "work.gestibile.typeLost":
    "The new type doesn't have these fields: they stay in the data but are no longer shown. {fields}",
  "work.gestibile.typeGo": "Change type",
  "work.gestibile.addChildType": "Type to add",
  "work.gestibile.addChild": "Add {type}",
  "work.gestibile.addChildPlaceholder": "Title ({type})",
  "work.gestibile.addChildButton": "Add {type}",
} satisfies Translation<typeof it>;

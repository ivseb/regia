// Work managed from the item page: due date, labels, followers, delete / move / change type, add children.
import type { Translation } from "../types";
import type it from "../it/lavoro-gestibile";

export default {
  "lavoro.gestibile.menu.delete": "Delete…",
  "lavoro.gestibile.menu.move": "Move to another team…",
  "lavoro.gestibile.menu.type": "Change type…",
  "lavoro.gestibile.cancel": "Cancel",
  "lavoro.gestibile.due": "Due date",
  "lavoro.gestibile.dueClear": "Remove the due date",
  "lavoro.gestibile.labels": "Labels",
  "lavoro.gestibile.labelRemove": "Remove the label {name}",
  "lavoro.gestibile.labelPlaceholder": "Pick or type a label",
  "lavoro.gestibile.labelAdd": "Add",
  "lavoro.gestibile.whyReporter": "reported it",
  "lavoro.gestibile.whyRole": "has a role",
  "lavoro.gestibile.you": "{name} (you)",
  "lavoro.gestibile.followerRemove": "Remove {name} from followers",
  "lavoro.gestibile.followerRemoveShort": "Remove",
  "lavoro.gestibile.followerAdd": "Add a person",
  "lavoro.gestibile.followerPick": "Pick a person",
  "lavoro.gestibile.deleteTitle": "Delete {key}?",
  "lavoro.gestibile.deleteNotAllowed": "You are not allowed to delete it.",
  "lavoro.gestibile.deleteChildren": {
    one: "It can't be deleted: it has {count} child item. Delete or move it first.",
    other: "It can't be deleted: it has {count} child items. Delete or move them first.",
  },
  "lavoro.gestibile.deleteLogged":
    "It can't be deleted: it has {hours} hours logged, and costs are never lost. Cancel it instead of deleting it.",
  "lavoro.gestibile.deleteBody":
    "«{title}» disappears from the board, the backlog and the lists. The change log keeps who deleted it and when.",
  "lavoro.gestibile.deleteSprint": "It also leaves sprint {sprint}.",
  "lavoro.gestibile.deleteLinks": {
    one: "It has {count} link to other items: the other item stays as it is.",
    other: "It has {count} links to other items: the other items stay as they are.",
  },
  "lavoro.gestibile.deleteGo": "Delete",
  "lavoro.gestibile.moveTitle": "Move {key} to another team?",
  "lavoro.gestibile.moveNone": "There is no other team where you can write and that works with this type.",
  "lavoro.gestibile.moveTo": "To team",
  "lavoro.gestibile.moveKey": "The key of {key} changes: the old one still opens it.",
  "lavoro.gestibile.moveChildren": {
    one: "{count} child item moves with it.",
    other: "{count} child items move with it.",
  },
  "lavoro.gestibile.moveParent": "It leaves {parent}, which stays in the previous team.",
  "lavoro.gestibile.moveSprint": "It leaves sprint {sprint} and goes to the bottom of the new team's backlog.",
  "lavoro.gestibile.movePhase":
    "The phase «{phase}» stays; if the new process doesn't have it, it takes the phase of the same category.",
  "lavoro.gestibile.moveGo": "Move",
  "lavoro.gestibile.typeTitle": "Change the type of {key}?",
  "lavoro.gestibile.typeNone": "There is no other work type to turn it into.",
  "lavoro.gestibile.typeNew": "New type",
  "lavoro.gestibile.typeProcess":
    "It follows the new type's process. The phase stays; if the new process doesn't have it, it takes the one of the same category. The key doesn't change.",
  "lavoro.gestibile.typeLost":
    "The new type doesn't have these fields: they stay in the data but are no longer shown. {fields}",
  "lavoro.gestibile.typeGo": "Change type",
  "lavoro.gestibile.addChildType": "Type to add",
  "lavoro.gestibile.addChild": "Add {type}",
  "lavoro.gestibile.addChildPlaceholder": "Title ({type})",
  "lavoro.gestibile.addChildButton": "Add {type}",
} satisfies Translation<typeof it>;

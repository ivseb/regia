// Traduzione inglese di it/settings-labels-list.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-labels-list";

export default {
  "settings.labelList.title": "Labels",
  "settings.labelList.intro": "The labels items carry. If one is wrong, rename or delete it: it applies to every item.",
  "settings.labelList.uses": { zero: "never used", one: "used {count} time", other: "used {count} times" },
  "settings.labelList.rename": "Rename",
  "settings.labelList.delete": "Delete",
  "settings.labelList.newName": "New name",
  "settings.labelList.save": "Save",
  "settings.labelList.cancel": "Cancel",
  "settings.labelList.deleteTitle": "Delete the label «{name}»?",
  "settings.labelList.deleteBody": {
    zero: "No item carries it: it just leaves the list.",
    one: "It is removed from the item that carries it. It does not come back on its own.",
    other: "It is removed from the {count} items that carry it. It does not come back on its own.",
  },
  "settings.labelList.deleteGo": "Delete the label",
} satisfies Translation<typeof it>;

// Traduzione inglese di it/settings-labels-list.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-labels-list";

export default {
  "settings.elencoEtichette.title": "Labels",
  "settings.elencoEtichette.intro":
    "The labels items carry. If one is wrong, rename or delete it: it applies to every item.",
  "settings.elencoEtichette.uses": { zero: "never used", one: "used {count} time", other: "used {count} times" },
  "settings.elencoEtichette.rename": "Rename",
  "settings.elencoEtichette.delete": "Delete",
  "settings.elencoEtichette.newName": "New name",
  "settings.elencoEtichette.save": "Save",
  "settings.elencoEtichette.cancel": "Cancel",
  "settings.elencoEtichette.deleteTitle": "Delete the label «{name}»?",
  "settings.elencoEtichette.deleteBody": {
    zero: "No item carries it: it just leaves the list.",
    one: "It is removed from the item that carries it. It does not come back on its own.",
    other: "It is removed from the {count} items that carry it. It does not come back on its own.",
  },
  "settings.elencoEtichette.deleteGo": "Delete the label",
} satisfies Translation<typeof it>;

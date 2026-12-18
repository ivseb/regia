// Settings → Labels: list, rename, delete.
import type { Translation } from "../types";
import type it from "../it/configurazione-elenco-etichette";

export default {
  "configurazione.elencoEtichette.title": "Labels",
  "configurazione.elencoEtichette.intro":
    "The labels items carry. If one is wrong, rename or delete it: it applies to every item.",
  "configurazione.elencoEtichette.uses": { zero: "never used", one: "used {count} time", other: "used {count} times" },
  "configurazione.elencoEtichette.rename": "Rename",
  "configurazione.elencoEtichette.delete": "Delete",
  "configurazione.elencoEtichette.newName": "New name",
  "configurazione.elencoEtichette.save": "Save",
  "configurazione.elencoEtichette.cancel": "Cancel",
  "configurazione.elencoEtichette.deleteTitle": "Delete the label «{name}»?",
  "configurazione.elencoEtichette.deleteBody": {
    zero: "No item carries it: it just leaves the list.",
    one: "It is removed from the item that carries it. It does not come back on its own.",
    other: "It is removed from the {count} items that carry it. It does not come back on its own.",
  },
  "configurazione.elencoEtichette.deleteGo": "Delete the label",
} satisfies Translation<typeof it>;

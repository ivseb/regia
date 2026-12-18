// Configurazione → Etichette: elenco, rinomina, elimina.
import type { Source } from "../types";

export default {
  "settings.labelList.title": "Etichette",
  "settings.labelList.intro":
    "Le etichette che gli elementi portano. Se una è sbagliata la rinomini o la elimini: vale per tutti gli elementi.",
  "settings.labelList.uses": {
    zero: "mai usata",
    one: "usata {count} volta",
    other: "usata {count} volte",
  },
  "settings.labelList.rename": "Rinomina",
  "settings.labelList.delete": "Elimina",
  "settings.labelList.newName": "Nuovo nome",
  "settings.labelList.save": "Salva",
  "settings.labelList.cancel": "Annulla",
  "settings.labelList.deleteTitle": "Eliminare l'etichetta «{name}»?",
  "settings.labelList.deleteBody": {
    zero: "Nessun elemento la porta: sparisce dall'elenco.",
    one: "La si toglie dall'elemento che la porta. Non si può rimettere da sola.",
    other: "La si toglie dai {count} elementi che la portano. Non si può rimettere da sola.",
  },
  "settings.labelList.deleteGo": "Elimina l'etichetta",
} satisfies Source;

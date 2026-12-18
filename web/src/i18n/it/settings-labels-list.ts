// Configurazione → Etichette: elenco, rinomina, elimina.
import type { Source } from "../types";

export default {
  "settings.elencoEtichette.title": "Etichette",
  "settings.elencoEtichette.intro":
    "Le etichette che gli elementi portano. Se una è sbagliata la rinomini o la elimini: vale per tutti gli elementi.",
  "settings.elencoEtichette.uses": {
    zero: "mai usata",
    one: "usata {count} volta",
    other: "usata {count} volte",
  },
  "settings.elencoEtichette.rename": "Rinomina",
  "settings.elencoEtichette.delete": "Elimina",
  "settings.elencoEtichette.newName": "Nuovo nome",
  "settings.elencoEtichette.save": "Salva",
  "settings.elencoEtichette.cancel": "Annulla",
  "settings.elencoEtichette.deleteTitle": "Eliminare l'etichetta «{name}»?",
  "settings.elencoEtichette.deleteBody": {
    zero: "Nessun elemento la porta: sparisce dall'elenco.",
    one: "La si toglie dall'elemento che la porta. Non si può rimettere da sola.",
    other: "La si toglie dai {count} elementi che la portano. Non si può rimettere da sola.",
  },
  "settings.elencoEtichette.deleteGo": "Elimina l'etichetta",
} satisfies Source;

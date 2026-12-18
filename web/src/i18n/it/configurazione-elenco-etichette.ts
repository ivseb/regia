// Configurazione → Etichette: elenco, rinomina, elimina.
import type { Source } from "../types";

export default {
  "configurazione.elencoEtichette.title": "Etichette",
  "configurazione.elencoEtichette.intro":
    "Le etichette che gli elementi portano. Se una è sbagliata la rinomini o la elimini: vale per tutti gli elementi.",
  "configurazione.elencoEtichette.uses": {
    zero: "mai usata",
    one: "usata {count} volta",
    other: "usata {count} volte",
  },
  "configurazione.elencoEtichette.rename": "Rinomina",
  "configurazione.elencoEtichette.delete": "Elimina",
  "configurazione.elencoEtichette.newName": "Nuovo nome",
  "configurazione.elencoEtichette.save": "Salva",
  "configurazione.elencoEtichette.cancel": "Annulla",
  "configurazione.elencoEtichette.deleteTitle": "Eliminare l'etichetta «{name}»?",
  "configurazione.elencoEtichette.deleteBody": {
    zero: "Nessun elemento la porta: sparisce dall'elenco.",
    one: "La si toglie dall'elemento che la porta. Non si può rimettere da sola.",
    other: "La si toglie dai {count} elementi che la portano. Non si può rimettere da sola.",
  },
  "configurazione.elencoEtichette.deleteGo": "Elimina l'etichetta",
} satisfies Source;

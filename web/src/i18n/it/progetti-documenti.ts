// Progetti, documenti (simulazione «Voltaria»): la scheda «Documenti» del progetto, il modello «Scheda di
// progetto» e i testi che dicono di che cosa si parla (la wiki personale, «riguarda» al posto di «evidenza»).
import type { Source } from "../types";

export default {
  "progetti.documenti.tab": "Documenti",
  "progetti.documenti.title": "Documenti del progetto",
  "progetti.documenti.intro":
    "Le pagine di documentazione collegate a questo progetto: la scheda di progetto, i verbali, le decisioni, le guide. Vivono in Documenti e qui si ritrovano.",
  "progetti.documenti.emptyTitle": "Nessun documento collegato",
  "progetti.documenti.emptyText":
    "Qui trovi tutto ciò che documenta il progetto, in un posto solo. Comincia dalla scheda di progetto: obiettivo, perimetro, persone, piano, budget, rischi e decisioni in una pagina, già compilata con ciò che il progetto sa di sé.",
  "progetti.documenti.write": "Scrivi la scheda di progetto",
  "progetti.documenti.writeGo": "Crea la scheda",
  "progetti.documenti.writeHelp":
    "La pagina nasce in questo spazio, già collegata al progetto, e si apre per essere completata.",
  "progetti.documenti.space": "Spazio di documentazione",
  "progetti.documenti.link": "Collega una pagina esistente",
  "progetti.documenti.linkField": "Pagina da collegare",
  "progetti.documenti.linkPlaceholder": "Cerca per titolo",
  "progetti.documenti.updated": "aggiornata il {date}",
  "progetti.documenti.noSpace":
    "Non c'è ancora uno spazio di documentazione: crearne uno è il primo passo per scrivere e collegare le pagine.",
  "progetti.documenti.noWrite":
    "Non puoi scrivere in nessuno spazio di documentazione: chiedi a chi ne è responsabile di darti l'accesso in scrittura.",
  "progetti.documenti.goDocs": "Vai a Documenti",

  // Wiki personale: il nome dice che è la tua.
  "progetti.documenti.wikiHint":
    "Aggiunge alla tua wiki personale: sono appunti privati, li vedi solo tu finché non ne condividi una pagina.",

  // Riquadro di collegamento nel documento, quando non c'è un controllo da dimostrare.
  "progetti.documenti.evidence.title": "Questo documento riguarda…",
} satisfies Source;

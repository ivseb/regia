// Progetti, documenti (simulazione «Voltaria»): la scheda «Documenti» del progetto, il modello «Scheda di
// progetto» e i testi che dicono di che cosa si parla (la wiki personale, «riguarda» al posto di «evidenza»).
import type { Source } from "../types";

export default {
  "projects.documenti.tab": "Documenti",
  "projects.documenti.title": "Documenti del progetto",
  "projects.documenti.intro":
    "Le pagine di documentazione collegate a questo progetto: la scheda di progetto, i verbali, le decisioni, le guide. Vivono in Documenti e qui si ritrovano.",
  "projects.documenti.emptyTitle": "Nessun documento collegato",
  "projects.documenti.emptyText":
    "Qui trovi tutto ciò che documenta il progetto, in un posto solo. Comincia dalla scheda di progetto: obiettivo, perimetro, persone, piano, budget, rischi e decisioni in una pagina, già compilata con ciò che il progetto sa di sé.",
  "projects.documenti.write": "Scrivi la scheda di progetto",
  "projects.documenti.writeGo": "Crea la scheda",
  "projects.documenti.writeHelp":
    "La pagina nasce in questo spazio, già collegata al progetto, e si apre per essere completata.",
  "projects.documenti.space": "Spazio di documentazione",
  "projects.documenti.link": "Collega una pagina esistente",
  "projects.documenti.linkField": "Pagina da collegare",
  "projects.documenti.linkPlaceholder": "Cerca per titolo",
  "projects.documenti.updated": "aggiornata il {date}",
  "projects.documenti.noSpace":
    "Non c'è ancora uno spazio di documentazione: crearne uno è il primo passo per scrivere e collegare le pagine.",
  "projects.documenti.noWrite":
    "Non puoi scrivere in nessuno spazio di documentazione: chiedi a chi ne è responsabile di darti l'accesso in scrittura.",
  "projects.documenti.goDocs": "Vai a Documenti",

  // Wiki personale: il nome dice che è la tua.
  "projects.documenti.wikiHint":
    "Aggiunge alla tua wiki personale: sono appunti privati, li vedi solo tu finché non ne condividi una pagina.",

  // Riquadro di collegamento nel documento, quando non c'è un controllo da dimostrare.
  "projects.documenti.evidence.title": "Questo documento riguarda…",
} satisfies Source;

// Dettaglio di un rilascio (/releases/$id): «Sicurezza di questa versione» e «Dove è arrivata»
// (web/src/pages/devsecops/Release.tsx).
import type { Source } from "../types";

export default {
  "release.sicurezza.titolo": "Sicurezza di questa versione",
  "release.sicurezza.at_release": "Al rilascio",
  "release.sicurezza.oggi": "Oggi",
  "release.sicurezza.never_analyzed": "Mai analizzata: nessuna analisi delle vulnerabilità di questa versione.",
  "release.sicurezza.none_first": "Nessuna analisi fatta prima del rilascio.",
  "release.sicurezza.critiche": { one: "{count} critica", other: "{count} critiche" },
  "release.sicurezza.high_pl": { one: "{count} alta", other: "{count} alte" },
  "release.sicurezza.kev": {
    one: "{count} usata in attacchi nel mondo",
    other: "{count} usate in attacchi nel mondo",
  },
  "release.sicurezza.fixable": { one: "{count} correggibile", other: "{count} correggibili" },
  "release.sicurezza.analysis_of_the": "Analisi del {data}, fatta con {scanner}",
  "release.sicurezza.only_to_decide":
    "Contano le vulnerabilità ancora da decidere: eccezioni, falsi positivi e «non ci riguarda» no.",
  "release.sicurezza.new_since_then": {
    one: "{count} critica o alta in più rispetto al rilascio",
    other: "{count} critiche o alte in più rispetto al rilascio",
  },
  "release.sicurezza.less_since": {
    one: "{count} critica o alta in meno rispetto al rilascio",
    other: "{count} critiche o alte in meno rispetto al rilascio",
  },
  "release.sicurezza.sbom": {
    one: "SBOM {formato} con {count} componente, ricevuta il {data}",
    other: "SBOM {formato} con {count} componenti, ricevuta il {data}",
  },
  "release.sicurezza.no_sbom": "Nessuna SBOM per questa versione.",
  "release.sicurezza.controlli.ok": "Controlli del commit rilasciato: tutti passati.",
  "release.sicurezza.controlli.warn": "Controlli del commit rilasciato: passati con avvisi.",
  "release.sicurezza.controlli.exception":
    "Controlli del commit rilasciato: un controllo bloccante è stato saltato con un'eccezione.",
  "release.sicurezza.controlli.failed": "Controlli del commit rilasciato: un controllo bloccante è fallito.",
  "release.sicurezza.controlli.none": "La pipeline non ha mandato l'esito dei controlli di questo commit.",
  "release.sicurezza.declaredItems": "La pipeline ha dichiarato al rilascio {critiche} critiche e {alte} alte.",
  "release.sicurezza.see_vulnerability": "Vulnerabilità di {servizio}",
  "release.sicurezza.arrived.titolo": "Dove è arrivata",
  "release.sicurezza.arrived.nessuna": "Nessun deploy riuscito di questa versione.",
  "release.sicurezza.arrived.produzione": "produzione",
  "release.sicurezza.arrived.dal": "dal {data}",
  "release.sicurezza.arrived.gira": "gira ancora",
  "release.sicurezza.arrived.replaced": "poi sostituita dalla {versione} il {data}",
  "release.sicurezza.arrived.decommissioned": "installazione dismessa il {data}",
  "release.sicurezza.arrived.rilascio": "rilascio",
  "release.sicurezza.arrived.aiuto": "Per ogni ambiente, il primo deploy riuscito di {versione} di {servizio}.",
} satisfies Source;

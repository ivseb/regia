// Dettaglio di un rilascio (/releases/$id): «Sicurezza di questa versione» e «Dove è arrivata»
// (web/src/pages/Release.tsx).
import type { Source } from "../types";

export default {
  "release.sicurezza.titolo": "Sicurezza di questa versione",
  "release.sicurezza.al_rilascio": "Al rilascio",
  "release.sicurezza.oggi": "Oggi",
  "release.sicurezza.mai_analizzata": "Mai analizzata: nessuna analisi delle vulnerabilità di questa versione.",
  "release.sicurezza.nessuna_prima": "Nessuna analisi fatta prima del rilascio.",
  "release.sicurezza.critiche": { one: "{count} critica", other: "{count} critiche" },
  "release.sicurezza.alte": { one: "{count} alta", other: "{count} alte" },
  "release.sicurezza.kev": {
    one: "{count} usata in attacchi nel mondo",
    other: "{count} usate in attacchi nel mondo",
  },
  "release.sicurezza.correggibili": { one: "{count} correggibile", other: "{count} correggibili" },
  "release.sicurezza.analisi_del": "Analisi del {data}, fatta con {scanner}",
  "release.sicurezza.solo_da_decidere":
    "Contano le vulnerabilità ancora da decidere: eccezioni, falsi positivi e «non ci riguarda» no.",
  "release.sicurezza.nuove_da_allora": {
    one: "{count} critica o alta in più rispetto al rilascio",
    other: "{count} critiche o alte in più rispetto al rilascio",
  },
  "release.sicurezza.meno_da_allora": {
    one: "{count} critica o alta in meno rispetto al rilascio",
    other: "{count} critiche o alte in meno rispetto al rilascio",
  },
  "release.sicurezza.sbom": {
    one: "SBOM {formato} con {count} componente, ricevuta il {data}",
    other: "SBOM {formato} con {count} componenti, ricevuta il {data}",
  },
  "release.sicurezza.senza_sbom": "Nessuna SBOM per questa versione.",
  "release.sicurezza.controlli.ok": "Controlli del commit rilasciato: tutti passati.",
  "release.sicurezza.controlli.warn": "Controlli del commit rilasciato: passati con avvisi.",
  "release.sicurezza.controlli.exception":
    "Controlli del commit rilasciato: un controllo bloccante è stato saltato con un'eccezione.",
  "release.sicurezza.controlli.failed": "Controlli del commit rilasciato: un controllo bloccante è fallito.",
  "release.sicurezza.controlli.none": "La pipeline non ha mandato l'esito dei controlli di questo commit.",
  "release.sicurezza.dichiarate": "La pipeline ha dichiarato al rilascio {critiche} critiche e {alte} alte.",
  "release.sicurezza.vedi_vulnerabilita": "Vulnerabilità di {servizio}",
  "release.sicurezza.arrivata.titolo": "Dove è arrivata",
  "release.sicurezza.arrivata.nessuna": "Nessun deploy riuscito di questa versione.",
  "release.sicurezza.arrivata.produzione": "produzione",
  "release.sicurezza.arrivata.dal": "dal {data}",
  "release.sicurezza.arrivata.gira": "gira ancora",
  "release.sicurezza.arrivata.sostituita": "poi sostituita dalla {versione} il {data}",
  "release.sicurezza.arrivata.dismessa": "installazione dismessa il {data}",
  "release.sicurezza.arrivata.rilascio": "rilascio",
  "release.sicurezza.arrivata.aiuto": "Per ogni ambiente, il primo deploy riuscito di {versione} di {servizio}.",
} satisfies Source;

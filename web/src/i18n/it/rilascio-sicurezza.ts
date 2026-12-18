// Dettaglio di un rilascio (/rilasci/$id): «Sicurezza di questa versione» e «Dove è arrivata»
// (web/src/pages/Rilascio.tsx).
import type { Source } from "../types";

export default {
  "rilascio.sicurezza.titolo": "Sicurezza di questa versione",
  "rilascio.sicurezza.al_rilascio": "Al rilascio",
  "rilascio.sicurezza.oggi": "Oggi",
  "rilascio.sicurezza.mai_analizzata": "Mai analizzata: nessuna analisi delle vulnerabilità di questa versione.",
  "rilascio.sicurezza.nessuna_prima": "Nessuna analisi fatta prima del rilascio.",
  "rilascio.sicurezza.critiche": { one: "{count} critica", other: "{count} critiche" },
  "rilascio.sicurezza.alte": { one: "{count} alta", other: "{count} alte" },
  "rilascio.sicurezza.kev": {
    one: "{count} usata in attacchi nel mondo",
    other: "{count} usate in attacchi nel mondo",
  },
  "rilascio.sicurezza.correggibili": { one: "{count} correggibile", other: "{count} correggibili" },
  "rilascio.sicurezza.analisi_del": "Analisi del {data}, fatta con {scanner}",
  "rilascio.sicurezza.solo_da_decidere":
    "Contano le vulnerabilità ancora da decidere: eccezioni, falsi positivi e «non ci riguarda» no.",
  "rilascio.sicurezza.nuove_da_allora": {
    one: "{count} critica o alta in più rispetto al rilascio",
    other: "{count} critiche o alte in più rispetto al rilascio",
  },
  "rilascio.sicurezza.meno_da_allora": {
    one: "{count} critica o alta in meno rispetto al rilascio",
    other: "{count} critiche o alte in meno rispetto al rilascio",
  },
  "rilascio.sicurezza.sbom": {
    one: "SBOM {formato} con {count} componente, ricevuta il {data}",
    other: "SBOM {formato} con {count} componenti, ricevuta il {data}",
  },
  "rilascio.sicurezza.senza_sbom": "Nessuna SBOM per questa versione.",
  "rilascio.sicurezza.controlli.ok": "Controlli del commit rilasciato: tutti passati.",
  "rilascio.sicurezza.controlli.warn": "Controlli del commit rilasciato: passati con avvisi.",
  "rilascio.sicurezza.controlli.exception":
    "Controlli del commit rilasciato: un controllo bloccante è stato saltato con un'eccezione.",
  "rilascio.sicurezza.controlli.failed": "Controlli del commit rilasciato: un controllo bloccante è fallito.",
  "rilascio.sicurezza.controlli.none": "La pipeline non ha mandato l'esito dei controlli di questo commit.",
  "rilascio.sicurezza.dichiarate": "La pipeline ha dichiarato al rilascio {critiche} critiche e {alte} alte.",
  "rilascio.sicurezza.vedi_vulnerabilita": "Vulnerabilità di {servizio}",
  "rilascio.sicurezza.arrivata.titolo": "Dove è arrivata",
  "rilascio.sicurezza.arrivata.nessuna": "Nessun deploy riuscito di questa versione.",
  "rilascio.sicurezza.arrivata.produzione": "produzione",
  "rilascio.sicurezza.arrivata.dal": "dal {data}",
  "rilascio.sicurezza.arrivata.gira": "gira ancora",
  "rilascio.sicurezza.arrivata.sostituita": "poi sostituita dalla {versione} il {data}",
  "rilascio.sicurezza.arrivata.dismessa": "installazione dismessa il {data}",
  "rilascio.sicurezza.arrivata.rilascio": "rilascio",
  "rilascio.sicurezza.arrivata.aiuto": "Per ogni ambiente, il primo deploy riuscito di {versione} di {servizio}.",
} satisfies Source;

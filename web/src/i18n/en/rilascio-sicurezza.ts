// Release detail (/rilasci/$id): "Security of this version" and "Where it got to"
// (web/src/pages/Rilascio.tsx).
import type { Source } from "../types";

export default {
  "rilascio.sicurezza.titolo": "Security of this version",
  "rilascio.sicurezza.al_rilascio": "At release",
  "rilascio.sicurezza.oggi": "Today",
  "rilascio.sicurezza.mai_analizzata": "Never analyzed: no vulnerability analysis of this version.",
  "rilascio.sicurezza.nessuna_prima": "No analysis done before the release.",
  "rilascio.sicurezza.critiche": { one: "{count} critical", other: "{count} critical" },
  "rilascio.sicurezza.alte": { one: "{count} high", other: "{count} high" },
  "rilascio.sicurezza.kev": { one: "{count} used in attacks worldwide", other: "{count} used in attacks worldwide" },
  "rilascio.sicurezza.correggibili": { one: "{count} fixable", other: "{count} fixable" },
  "rilascio.sicurezza.analisi_del": "Analysis of {data}, done with {scanner}",
  "rilascio.sicurezza.solo_da_decidere":
    'Only vulnerabilities still to be decided count: exceptions, false positives and "not affected" don\'t.',
  "rilascio.sicurezza.nuove_da_allora": {
    one: "{count} more critical or high than at release",
    other: "{count} more critical or high than at release",
  },
  "rilascio.sicurezza.meno_da_allora": {
    one: "{count} fewer critical or high than at release",
    other: "{count} fewer critical or high than at release",
  },
  "rilascio.sicurezza.sbom": {
    one: "{formato} SBOM with {count} component, received on {data}",
    other: "{formato} SBOM with {count} components, received on {data}",
  },
  "rilascio.sicurezza.senza_sbom": "No SBOM for this version.",
  "rilascio.sicurezza.controlli.ok": "Checks of the released commit: all passed.",
  "rilascio.sicurezza.controlli.warn": "Checks of the released commit: passed with warnings.",
  "rilascio.sicurezza.controlli.exception":
    "Checks of the released commit: a blocking check was skipped with an exception.",
  "rilascio.sicurezza.controlli.failed": "Checks of the released commit: a blocking check failed.",
  "rilascio.sicurezza.controlli.none": "The pipeline did not send the check results of this commit.",
  "rilascio.sicurezza.dichiarate": "At release the pipeline declared {critiche} critical and {alte} high.",
  "rilascio.sicurezza.vedi_vulnerabilita": "Vulnerabilities of {servizio}",
  "rilascio.sicurezza.arrivata.titolo": "Where it got to",
  "rilascio.sicurezza.arrivata.nessuna": "No successful deploy of this version.",
  "rilascio.sicurezza.arrivata.produzione": "production",
  "rilascio.sicurezza.arrivata.dal": "since {data}",
  "rilascio.sicurezza.arrivata.gira": "still running",
  "rilascio.sicurezza.arrivata.sostituita": "then replaced by {versione} on {data}",
  "rilascio.sicurezza.arrivata.dismessa": "installation retired on {data}",
  "rilascio.sicurezza.arrivata.rilascio": "release",
  "rilascio.sicurezza.arrivata.aiuto": "For each environment, the first successful deploy of {versione} of {servizio}.",
} satisfies Source;

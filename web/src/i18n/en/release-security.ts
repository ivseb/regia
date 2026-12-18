// Traduzione inglese di it/release-security.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "release.sicurezza.titolo": "Security of this version",
  "release.sicurezza.al_rilascio": "At release",
  "release.sicurezza.oggi": "Today",
  "release.sicurezza.mai_analizzata": "Never analyzed: no vulnerability analysis of this version.",
  "release.sicurezza.nessuna_prima": "No analysis done before the release.",
  "release.sicurezza.critiche": { one: "{count} critical", other: "{count} critical" },
  "release.sicurezza.alte": { one: "{count} high", other: "{count} high" },
  "release.sicurezza.kev": { one: "{count} used in attacks worldwide", other: "{count} used in attacks worldwide" },
  "release.sicurezza.correggibili": { one: "{count} fixable", other: "{count} fixable" },
  "release.sicurezza.analisi_del": "Analysis of {data}, done with {scanner}",
  "release.sicurezza.solo_da_decidere":
    'Only vulnerabilities still to be decided count: exceptions, false positives and "not affected" don\'t.',
  "release.sicurezza.nuove_da_allora": {
    one: "{count} more critical or high than at release",
    other: "{count} more critical or high than at release",
  },
  "release.sicurezza.meno_da_allora": {
    one: "{count} fewer critical or high than at release",
    other: "{count} fewer critical or high than at release",
  },
  "release.sicurezza.sbom": {
    one: "{formato} SBOM with {count} component, received on {data}",
    other: "{formato} SBOM with {count} components, received on {data}",
  },
  "release.sicurezza.senza_sbom": "No SBOM for this version.",
  "release.sicurezza.controlli.ok": "Checks of the released commit: all passed.",
  "release.sicurezza.controlli.warn": "Checks of the released commit: passed with warnings.",
  "release.sicurezza.controlli.exception":
    "Checks of the released commit: a blocking check was skipped with an exception.",
  "release.sicurezza.controlli.failed": "Checks of the released commit: a blocking check failed.",
  "release.sicurezza.controlli.none": "The pipeline did not send the check results of this commit.",
  "release.sicurezza.dichiarate": "At release the pipeline declared {critiche} critical and {alte} high.",
  "release.sicurezza.vedi_vulnerabilita": "Vulnerabilities of {servizio}",
  "release.sicurezza.arrivata.titolo": "Where it got to",
  "release.sicurezza.arrivata.nessuna": "No successful deploy of this version.",
  "release.sicurezza.arrivata.produzione": "production",
  "release.sicurezza.arrivata.dal": "since {data}",
  "release.sicurezza.arrivata.gira": "still running",
  "release.sicurezza.arrivata.sostituita": "then replaced by {versione} on {data}",
  "release.sicurezza.arrivata.dismessa": "installation retired on {data}",
  "release.sicurezza.arrivata.rilascio": "release",
  "release.sicurezza.arrivata.aiuto": "For each environment, the first successful deploy of {versione} of {servizio}.",
} satisfies Source;

// Traduzione inglese di it/release-security.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "release.sicurezza.titolo": "Security of this version",
  "release.sicurezza.at_release": "At release",
  "release.sicurezza.oggi": "Today",
  "release.sicurezza.never_analyzed": "Never analyzed: no vulnerability analysis of this version.",
  "release.sicurezza.none_first": "No analysis done before the release.",
  "release.sicurezza.critiche": { one: "{count} critical", other: "{count} critical" },
  "release.sicurezza.high_pl": { one: "{count} high", other: "{count} high" },
  "release.sicurezza.kev": { one: "{count} used in attacks worldwide", other: "{count} used in attacks worldwide" },
  "release.sicurezza.fixable": { one: "{count} fixable", other: "{count} fixable" },
  "release.sicurezza.analysis_of_the": "Analysis of {data}, done with {scanner}",
  "release.sicurezza.only_to_decide":
    'Only vulnerabilities still to be decided count: exceptions, false positives and "not affected" don\'t.',
  "release.sicurezza.new_since_then": {
    one: "{count} more critical or high than at release",
    other: "{count} more critical or high than at release",
  },
  "release.sicurezza.less_since": {
    one: "{count} fewer critical or high than at release",
    other: "{count} fewer critical or high than at release",
  },
  "release.sicurezza.sbom": {
    one: "{formato} SBOM with {count} component, received on {data}",
    other: "{formato} SBOM with {count} components, received on {data}",
  },
  "release.sicurezza.no_sbom": "No SBOM for this version.",
  "release.sicurezza.controlli.ok": "Checks of the released commit: all passed.",
  "release.sicurezza.controlli.warn": "Checks of the released commit: passed with warnings.",
  "release.sicurezza.controlli.exception":
    "Checks of the released commit: a blocking check was skipped with an exception.",
  "release.sicurezza.controlli.failed": "Checks of the released commit: a blocking check failed.",
  "release.sicurezza.controlli.none": "The pipeline did not send the check results of this commit.",
  "release.sicurezza.declaredItems": "At release the pipeline declared {critiche} critical and {alte} high.",
  "release.sicurezza.see_vulnerability": "Vulnerabilities of {servizio}",
  "release.sicurezza.arrived.titolo": "Where it got to",
  "release.sicurezza.arrived.nessuna": "No successful deploy of this version.",
  "release.sicurezza.arrived.produzione": "production",
  "release.sicurezza.arrived.dal": "since {data}",
  "release.sicurezza.arrived.gira": "still running",
  "release.sicurezza.arrived.replaced": "then replaced by {versione} on {data}",
  "release.sicurezza.arrived.decommissioned": "installation retired on {data}",
  "release.sicurezza.arrived.rilascio": "release",
  "release.sicurezza.arrived.aiuto": "For each environment, the first successful deploy of {versione} of {servizio}.",
} satisfies Source;

// Traduzione inglese di it/application-third-parties.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/application-third-parties";

export default {
  "application.terzeparti.titolo": "Third-party software",
  "application.terzeparti.aggiornato.titolo": "Am I up to date?",
  "application.terzeparti.aggiornato.no_deploy":
    "No deployment declared: Regia does not know which version is running.",
  "application.terzeparti.aggiornato.no_version": "No running version declared.",
  "application.terzeparti.aggiornato.da": "since {quando}",
  "application.terzeparti.aggiornato.analyzed": "scanned {quando}",
  "application.terzeparti.aggiornato.never_analyzed": "never scanned",
  "application.terzeparti.aggiornato.produzione": "production",
  "application.terzeparti.aggiornato.pending": "Updates waiting, according to Renovate",
  "application.terzeparti.aggiornato.nessuno": "Renovate reports no updates waiting.",
  "application.terzeparti.aggiornato.stato_pending_approval": "Needs approval",
  "application.terzeparti.aggiornato.stato_open": "Pull request open",
  "application.terzeparti.aggiornato.trovato": "found {quando}",
  "application.terzeparti.aggiornato.servizio": "service {name}",
  "application.terzeparti.resolve.titolo": "What do I fix by updating?",
  "application.terzeparti.resolve.nessuna": "No vulnerabilities to fix.",
  "application.terzeparti.resolve.no_analysis":
    "No scan of a running version: without one, Regia cannot say how many vulnerabilities there are.",
  "application.terzeparti.resolve.with_fix": {
    one: "{count} has an upstream fix: it closes when the product ships with the updated packages.",
    other: "{count} have an upstream fix: they close when the product ships with the updated packages.",
  },
  "application.terzeparti.resolve.no_fix": {
    one: "{count} has no fix yet.",
    other: "{count} have no fix yet.",
  },
  "application.terzeparti.resolve.nota":
    "Until the pipeline analyzes the proposed image, Regia cannot tell how many an update closes.",
  "application.terzeparti.resolve.of_which": "of which {elenco}",
  "application.terzeparti.resolve.critiche": { one: "{count} critical", other: "{count} critical" },
  "application.terzeparti.resolve.high_pl": { one: "{count} high", other: "{count} high" },
  "application.terzeparti.resolve.altre": { one: "{count} of lower severity", other: "{count} of lower severity" },
  "application.terzeparti.resta.titolo": "What is left, and where is it",
  "application.terzeparti.resta.nessuna": "No vulnerability to fix is left.",
  "application.terzeparti.resta.prime": "To look at first",
  "application.terzeparti.resta.first_explain":
    "The ones used in attacks worldwide and the most severe in the product itself.",
  "application.terzeparti.resta.exploited": "Used in attacks worldwide",
  "application.terzeparti.resta.exploited_title":
    "In CISA's KEV catalog: someone has already used it in real attacks. It does not mean it happened to you.",
  "application.terzeparti.resta.fixed_in": "fixed in {version}",
  "application.terzeparti.resta.no_fix": "no fix",
  "application.terzeparti.resta.dove": "Where they are",
  "application.terzeparti.resta.gruppo_product": "The product itself",
  "application.terzeparti.resta.gruppo_bundled": "Programs bundled in the image",
  "application.terzeparti.resta.gruppo_os": "System packages inside the image",
  "application.terzeparti.resta.gruppo_libraries": "Bundled libraries",
  "application.terzeparti.resta.gruppo_libraries_tipo": "Bundled libraries ({tipo})",
  "application.terzeparti.resta.type_other": "other",
  "application.terzeparti.resta.summary_critical": { one: "{count} critical", other: "{count} critical" },
  "application.terzeparti.resta.summary_high": { one: "{count} high", other: "{count} high" },
  "application.terzeparti.resta.summary_other": {
    one: "{count} of lower severity",
    other: "{count} of lower severity",
  },
  "application.terzeparti.resta.summary_kev": {
    one: "{count} used in attacks worldwide",
    other: "{count} used in attacks worldwide",
  },
  "application.terzeparti.resta.summary_fix": "{count} with an upstream fix",
  "application.terzeparti.resta.package_counts": { one: "{count} vulnerability", other: "{count} vulnerabilities" },
  "application.terzeparti.resta.other_packages": { one: "and one more package", other: "and {count} more packages" },
  "application.terzeparti.resta.tutte": "All of them on the Vulnerabilities page",
  "application.terzeparti.resta.how_to_fix":
    "These vulnerabilities cannot be fixed from here: they close by updating the product.",
  "application.terzeparti.impatto.chiude": {
    one: "This update closes {count}{dettaglio}",
    other: "This update closes {count}{dettaglio}",
  },
  "application.terzeparti.impatto.does_not_close": "This update closes no vulnerability",
  "application.terzeparti.impatto.appear": { one: "{count} appears", other: "{count} appear" },
  "application.terzeparti.impatto.remain": { one: "{count} remains", other: "{count} remain" },
  "application.terzeparti.impatto.none_new": "none appear",
  "application.terzeparti.impatto.dettaglio": " ({elenco})",
  "application.terzeparti.impatto.critiche": { one: "{count} critical", other: "{count} critical" },
  "application.terzeparti.impatto.high_pl": { one: "{count} high", other: "{count} high" },
  "application.terzeparti.impatto.analyzed": "Analyzed image {target}, {quando}.",
  "application.terzeparti.impatto.analyzed_without_image": "Analyzed {quando}.",
} satisfies Translation<typeof it>;

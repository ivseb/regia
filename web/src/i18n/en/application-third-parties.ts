// Traduzione inglese di it/application-third-parties.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/application-third-parties";

export default {
  "application.terzeparti.titolo": "Third-party software",
  "application.terzeparti.aggiornato.titolo": "Am I up to date?",
  "application.terzeparti.aggiornato.nessun_deploy":
    "No deployment declared: Regia does not know which version is running.",
  "application.terzeparti.aggiornato.nessuna_versione": "No running version declared.",
  "application.terzeparti.aggiornato.da": "since {quando}",
  "application.terzeparti.aggiornato.analizzata": "scanned {quando}",
  "application.terzeparti.aggiornato.mai_analizzata": "never scanned",
  "application.terzeparti.aggiornato.produzione": "production",
  "application.terzeparti.aggiornato.in_attesa": "Updates waiting, according to Renovate",
  "application.terzeparti.aggiornato.nessuno": "Renovate reports no updates waiting.",
  "application.terzeparti.aggiornato.stato_pending_approval": "Needs approval",
  "application.terzeparti.aggiornato.stato_open": "Pull request open",
  "application.terzeparti.aggiornato.trovato": "found {quando}",
  "application.terzeparti.aggiornato.servizio": "service {name}",
  "application.terzeparti.risolvo.titolo": "What do I fix by updating?",
  "application.terzeparti.risolvo.nessuna": "No vulnerabilities to fix.",
  "application.terzeparti.risolvo.senza_analisi":
    "No scan of a running version: without one, Regia cannot say how many vulnerabilities there are.",
  "application.terzeparti.risolvo.con_correzione": {
    one: "{count} has an upstream fix: it closes when the product ships with the updated packages.",
    other: "{count} have an upstream fix: they close when the product ships with the updated packages.",
  },
  "application.terzeparti.risolvo.senza_correzione": {
    one: "{count} has no fix yet.",
    other: "{count} have no fix yet.",
  },
  "application.terzeparti.risolvo.nota":
    "Until the pipeline analyzes the proposed image, Regia cannot tell how many an update closes.",
  "application.terzeparti.risolvo.di_cui": "of which {elenco}",
  "application.terzeparti.risolvo.critiche": { one: "{count} critical", other: "{count} critical" },
  "application.terzeparti.risolvo.alte": { one: "{count} high", other: "{count} high" },
  "application.terzeparti.risolvo.altre": { one: "{count} of lower severity", other: "{count} of lower severity" },
  "application.terzeparti.resta.titolo": "What is left, and where is it",
  "application.terzeparti.resta.nessuna": "No vulnerability to fix is left.",
  "application.terzeparti.resta.prime": "To look at first",
  "application.terzeparti.resta.prime_spiega":
    "The ones used in attacks worldwide and the most severe in the product itself.",
  "application.terzeparti.resta.sfruttata": "Used in attacks worldwide",
  "application.terzeparti.resta.sfruttata_title":
    "In CISA's KEV catalog: someone has already used it in real attacks. It does not mean it happened to you.",
  "application.terzeparti.resta.corretta_in": "fixed in {version}",
  "application.terzeparti.resta.senza_correzione": "no fix",
  "application.terzeparti.resta.dove": "Where they are",
  "application.terzeparti.resta.gruppo_product": "The product itself",
  "application.terzeparti.resta.gruppo_bundled": "Programs bundled in the image",
  "application.terzeparti.resta.gruppo_os": "System packages inside the image",
  "application.terzeparti.resta.gruppo_libraries": "Bundled libraries",
  "application.terzeparti.resta.gruppo_libraries_tipo": "Bundled libraries ({tipo})",
  "application.terzeparti.resta.tipo_altro": "other",
  "application.terzeparti.resta.sintesi_critiche": { one: "{count} critical", other: "{count} critical" },
  "application.terzeparti.resta.sintesi_alte": { one: "{count} high", other: "{count} high" },
  "application.terzeparti.resta.sintesi_altre": {
    one: "{count} of lower severity",
    other: "{count} of lower severity",
  },
  "application.terzeparti.resta.sintesi_kev": {
    one: "{count} used in attacks worldwide",
    other: "{count} used in attacks worldwide",
  },
  "application.terzeparti.resta.sintesi_correzione": "{count} with an upstream fix",
  "application.terzeparti.resta.pacchetto_conta": { one: "{count} vulnerability", other: "{count} vulnerabilities" },
  "application.terzeparti.resta.altri_pacchetti": { one: "and one more package", other: "and {count} more packages" },
  "application.terzeparti.resta.tutte": "All of them on the Vulnerabilities page",
  "application.terzeparti.resta.come_si_correggono":
    "These vulnerabilities cannot be fixed from here: they close by updating the product.",
  "application.terzeparti.impatto.chiude": {
    one: "This update closes {count}{dettaglio}",
    other: "This update closes {count}{dettaglio}",
  },
  "application.terzeparti.impatto.non_chiude": "This update closes no vulnerability",
  "application.terzeparti.impatto.compaiono": { one: "{count} appears", other: "{count} appear" },
  "application.terzeparti.impatto.restano": { one: "{count} remains", other: "{count} remain" },
  "application.terzeparti.impatto.nessuna_nuova": "none appear",
  "application.terzeparti.impatto.dettaglio": " ({elenco})",
  "application.terzeparti.impatto.critiche": { one: "{count} critical", other: "{count} critical" },
  "application.terzeparti.impatto.alte": { one: "{count} high", other: "{count} high" },
  "application.terzeparti.impatto.analizzata": "Analyzed image {target}, {quando}.",
  "application.terzeparti.impatto.analizzata_senza_immagine": "Analyzed {quando}.",
} satisfies Translation<typeof it>;

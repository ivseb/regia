// Third-party software block on the application page (SchedaTerzeParti.tsx):
// "Am I up to date?", "What do I fix by updating?", "What is left, and where is it".
import type { Translation } from "../types";
import type it from "../it/applicazione-terzeparti";

export default {
  "applicazione.terzeparti.titolo": "Third-party software",
  "applicazione.terzeparti.aggiornato.titolo": "Am I up to date?",
  "applicazione.terzeparti.aggiornato.nessun_deploy":
    "No deployment declared: Regia does not know which version is running.",
  "applicazione.terzeparti.aggiornato.nessuna_versione": "No running version declared.",
  "applicazione.terzeparti.aggiornato.da": "since {quando}",
  "applicazione.terzeparti.aggiornato.analizzata": "scanned {quando}",
  "applicazione.terzeparti.aggiornato.mai_analizzata": "never scanned",
  "applicazione.terzeparti.aggiornato.produzione": "production",
  "applicazione.terzeparti.aggiornato.in_attesa": "Updates waiting, according to Renovate",
  "applicazione.terzeparti.aggiornato.nessuno": "Renovate reports no updates waiting.",
  "applicazione.terzeparti.aggiornato.stato_pending_approval": "Needs approval",
  "applicazione.terzeparti.aggiornato.stato_open": "Pull request open",
  "applicazione.terzeparti.aggiornato.trovato": "found {quando}",
  "applicazione.terzeparti.aggiornato.servizio": "service {name}",
  "applicazione.terzeparti.risolvo.titolo": "What do I fix by updating?",
  "applicazione.terzeparti.risolvo.nessuna": "No vulnerabilities to fix.",
  "applicazione.terzeparti.risolvo.senza_analisi":
    "No scan of a running version: without one, Regia cannot say how many vulnerabilities there are.",
  "applicazione.terzeparti.risolvo.con_correzione": {
    one: "{count} has an upstream fix: it closes when the product ships with the updated packages.",
    other: "{count} have an upstream fix: they close when the product ships with the updated packages.",
  },
  "applicazione.terzeparti.risolvo.senza_correzione": {
    one: "{count} has no fix yet.",
    other: "{count} have no fix yet.",
  },
  "applicazione.terzeparti.risolvo.nota":
    "Until the pipeline analyzes the proposed image, Regia cannot tell how many an update closes.",
  "applicazione.terzeparti.risolvo.di_cui": "of which {elenco}",
  "applicazione.terzeparti.risolvo.critiche": { one: "{count} critical", other: "{count} critical" },
  "applicazione.terzeparti.risolvo.alte": { one: "{count} high", other: "{count} high" },
  "applicazione.terzeparti.risolvo.altre": { one: "{count} of lower severity", other: "{count} of lower severity" },
  "applicazione.terzeparti.resta.titolo": "What is left, and where is it",
  "applicazione.terzeparti.resta.nessuna": "No vulnerability to fix is left.",
  "applicazione.terzeparti.resta.prime": "To look at first",
  "applicazione.terzeparti.resta.prime_spiega":
    "The ones used in attacks worldwide and the most severe in the product itself.",
  "applicazione.terzeparti.resta.sfruttata": "Used in attacks worldwide",
  "applicazione.terzeparti.resta.sfruttata_title":
    "In CISA's KEV catalog: someone has already used it in real attacks. It does not mean it happened to you.",
  "applicazione.terzeparti.resta.corretta_in": "fixed in {version}",
  "applicazione.terzeparti.resta.senza_correzione": "no fix",
  "applicazione.terzeparti.resta.dove": "Where they are",
  "applicazione.terzeparti.resta.gruppo_product": "The product itself",
  "applicazione.terzeparti.resta.gruppo_bundled": "Programs bundled in the image",
  "applicazione.terzeparti.resta.gruppo_os": "System packages inside the image",
  "applicazione.terzeparti.resta.gruppo_libraries": "Bundled libraries",
  "applicazione.terzeparti.resta.gruppo_libraries_tipo": "Bundled libraries ({tipo})",
  "applicazione.terzeparti.resta.tipo_altro": "other",
  "applicazione.terzeparti.resta.sintesi_critiche": { one: "{count} critical", other: "{count} critical" },
  "applicazione.terzeparti.resta.sintesi_alte": { one: "{count} high", other: "{count} high" },
  "applicazione.terzeparti.resta.sintesi_altre": {
    one: "{count} of lower severity",
    other: "{count} of lower severity",
  },
  "applicazione.terzeparti.resta.sintesi_kev": {
    one: "{count} used in attacks worldwide",
    other: "{count} used in attacks worldwide",
  },
  "applicazione.terzeparti.resta.sintesi_correzione": "{count} with an upstream fix",
  "applicazione.terzeparti.resta.pacchetto_conta": { one: "{count} vulnerability", other: "{count} vulnerabilities" },
  "applicazione.terzeparti.resta.altri_pacchetti": { one: "and one more package", other: "and {count} more packages" },
  "applicazione.terzeparti.resta.tutte": "All of them on the Vulnerabilities page",
  "applicazione.terzeparti.resta.come_si_correggono":
    "These vulnerabilities cannot be fixed from here: they close by updating the product.",
  "applicazione.terzeparti.impatto.chiude": {
    one: "This update closes {count}{dettaglio}",
    other: "This update closes {count}{dettaglio}",
  },
  "applicazione.terzeparti.impatto.non_chiude": "This update closes no vulnerability",
  "applicazione.terzeparti.impatto.compaiono": { one: "{count} appears", other: "{count} appear" },
  "applicazione.terzeparti.impatto.restano": { one: "{count} remains", other: "{count} remain" },
  "applicazione.terzeparti.impatto.nessuna_nuova": "none appear",
  "applicazione.terzeparti.impatto.dettaglio": " ({elenco})",
  "applicazione.terzeparti.impatto.critiche": { one: "{count} critical", other: "{count} critical" },
  "applicazione.terzeparti.impatto.alte": { one: "{count} high", other: "{count} high" },
  "applicazione.terzeparti.impatto.analizzata": "Analyzed image {target}, {quando}.",
  "applicazione.terzeparti.impatto.analizzata_senza_immagine": "Analyzed {quando}.",
} satisfies Translation<typeof it>;

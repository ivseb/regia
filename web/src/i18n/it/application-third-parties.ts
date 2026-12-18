// Scheda del software di terze parti nella pagina dell'applicazione (ThirdPartiesTab.tsx):
// «Sono aggiornato?», «Cosa risolvo aggiornando?», «Cosa resta, e dove sta».
import type { Source } from "../types";

export default {
  "application.terzeparti.titolo": "Software di terze parti",
  "application.terzeparti.aggiornato.titolo": "Sono aggiornato?",
  "application.terzeparti.aggiornato.no_deploy": "Nessun deploy dichiarato: Regia non sa quale versione gira.",
  "application.terzeparti.aggiornato.no_version": "Nessuna versione in esercizio dichiarata.",
  "application.terzeparti.aggiornato.da": "da {quando}",
  "application.terzeparti.aggiornato.analyzed": "analizzata {quando}",
  "application.terzeparti.aggiornato.never_analyzed": "mai analizzata",
  "application.terzeparti.aggiornato.produzione": "produzione",
  "application.terzeparti.aggiornato.pending": "Aggiornamenti in attesa secondo Renovate",
  "application.terzeparti.aggiornato.nessuno": "Renovate non segnala aggiornamenti in attesa.",
  "application.terzeparti.aggiornato.stato_pending_approval": "Da approvare",
  "application.terzeparti.aggiornato.stato_open": "Proposta aperta",
  "application.terzeparti.aggiornato.trovato": "trovato {quando}",
  "application.terzeparti.aggiornato.servizio": "servizio {name}",
  "application.terzeparti.resolve.titolo": "Cosa risolvo aggiornando?",
  "application.terzeparti.resolve.nessuna": "Nessuna vulnerabilità da correggere.",
  "application.terzeparti.resolve.no_analysis":
    "Nessuna analisi di una versione in esercizio: senza, non si può dire quante vulnerabilità ci siano.",
  "application.terzeparti.resolve.with_fix": {
    one: "{count} ha una correzione a monte: si chiude quando il prodotto esce con i pacchetti aggiornati.",
    other: "{count} hanno una correzione a monte: si chiudono quando il prodotto esce con i pacchetti aggiornati.",
  },
  "application.terzeparti.resolve.no_fix": {
    one: "{count} non ha ancora una correzione.",
    other: "{count} non hanno ancora una correzione.",
  },
  "application.terzeparti.resolve.nota":
    "Finché la pipeline non analizza l'immagine proposta, Regia non può dire quante ne chiude un aggiornamento.",
  "application.terzeparti.resolve.of_which": "di cui {elenco}",
  "application.terzeparti.resolve.critiche": { one: "{count} critica", other: "{count} critiche" },
  "application.terzeparti.resolve.high_pl": { one: "{count} alta", other: "{count} alte" },
  "application.terzeparti.resolve.altre": { one: "{count} di gravità minore", other: "{count} di gravità minore" },
  "application.terzeparti.resta.titolo": "Cosa resta, e dove sta",
  "application.terzeparti.resta.nessuna": "Non resta nessuna vulnerabilità da correggere.",
  "application.terzeparti.resta.prime": "Da guardare per prime",
  "application.terzeparti.resta.first_explain":
    "Quelle usate in attacchi nel mondo e le più gravi del prodotto stesso.",
  "application.terzeparti.resta.exploited": "Usata in attacchi nel mondo",
  "application.terzeparti.resta.exploited_title":
    "Nel catalogo KEV della CISA: qualcuno l'ha già usata in attacchi reali. Non vuol dire che sia successo a voi.",
  "application.terzeparti.resta.fixed_in": "corretta in {version}",
  "application.terzeparti.resta.no_fix": "senza correzione",
  "application.terzeparti.resta.dove": "Dove stanno",
  "application.terzeparti.resta.gruppo_product": "Il prodotto stesso",
  "application.terzeparti.resta.gruppo_bundled": "Programmi inclusi nell'immagine",
  "application.terzeparti.resta.gruppo_os": "Pacchetti del sistema dentro l'immagine",
  "application.terzeparti.resta.gruppo_libraries": "Librerie incluse",
  "application.terzeparti.resta.gruppo_libraries_tipo": "Librerie incluse ({tipo})",
  "application.terzeparti.resta.type_other": "altro",
  "application.terzeparti.resta.summary_critical": { one: "{count} critica", other: "{count} critiche" },
  "application.terzeparti.resta.summary_high": { one: "{count} alta", other: "{count} alte" },
  "application.terzeparti.resta.summary_other": {
    one: "{count} di gravità minore",
    other: "{count} di gravità minore",
  },
  "application.terzeparti.resta.summary_kev": {
    one: "{count} usata in attacchi nel mondo",
    other: "{count} usate in attacchi nel mondo",
  },
  "application.terzeparti.resta.summary_fix": "{count} con correzione a monte",
  "application.terzeparti.resta.package_counts": { one: "{count} vulnerabilità", other: "{count} vulnerabilità" },
  "application.terzeparti.resta.other_packages": { one: "e un altro pacchetto", other: "e altri {count} pacchetti" },
  "application.terzeparti.resta.tutte": "Tutte nella pagina Vulnerabilità",
  "application.terzeparti.resta.how_to_fix":
    "Queste vulnerabilità non si correggono da qui: si chiudono aggiornando il prodotto.",
  "application.terzeparti.impatto.chiude": {
    one: "Con questo aggiornamento si chiude {count}{dettaglio}",
    other: "Con questo aggiornamento si chiudono {count}{dettaglio}",
  },
  "application.terzeparti.impatto.does_not_close": "Con questo aggiornamento non si chiude nessuna vulnerabilità",
  "application.terzeparti.impatto.appear": { one: "ne compare {count}", other: "ne compaiono {count}" },
  "application.terzeparti.impatto.remain": { one: "ne resta {count}", other: "ne restano {count}" },
  "application.terzeparti.impatto.none_new": "non ne compare nessuna",
  "application.terzeparti.impatto.dettaglio": " ({elenco})",
  "application.terzeparti.impatto.critiche": { one: "{count} critica", other: "{count} critiche" },
  "application.terzeparti.impatto.high_pl": { one: "{count} alta", other: "{count} alte" },
  "application.terzeparti.impatto.analyzed": "Analizzata l'immagine {target}, {quando}.",
  "application.terzeparti.impatto.analyzed_without_image": "Analizzata {quando}.",
} satisfies Source;

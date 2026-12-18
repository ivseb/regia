// Scheda del software di terze parti nella pagina dell'applicazione (SchedaTerzeParti.tsx):
// «Sono aggiornato?», «Cosa risolvo aggiornando?», «Cosa resta, e dove sta».
import type { Source } from "../types";

export default {
  "applicazione.terzeparti.titolo": "Software di terze parti",
  "applicazione.terzeparti.aggiornato.titolo": "Sono aggiornato?",
  "applicazione.terzeparti.aggiornato.nessun_deploy": "Nessun deploy dichiarato: Regia non sa quale versione gira.",
  "applicazione.terzeparti.aggiornato.nessuna_versione": "Nessuna versione in esercizio dichiarata.",
  "applicazione.terzeparti.aggiornato.da": "da {quando}",
  "applicazione.terzeparti.aggiornato.analizzata": "analizzata {quando}",
  "applicazione.terzeparti.aggiornato.mai_analizzata": "mai analizzata",
  "applicazione.terzeparti.aggiornato.produzione": "produzione",
  "applicazione.terzeparti.aggiornato.in_attesa": "Aggiornamenti in attesa secondo Renovate",
  "applicazione.terzeparti.aggiornato.nessuno": "Renovate non segnala aggiornamenti in attesa.",
  "applicazione.terzeparti.aggiornato.stato_pending_approval": "Da approvare",
  "applicazione.terzeparti.aggiornato.stato_open": "Proposta aperta",
  "applicazione.terzeparti.aggiornato.trovato": "trovato {quando}",
  "applicazione.terzeparti.aggiornato.servizio": "servizio {name}",
  "applicazione.terzeparti.risolvo.titolo": "Cosa risolvo aggiornando?",
  "applicazione.terzeparti.risolvo.nessuna": "Nessuna vulnerabilità da correggere.",
  "applicazione.terzeparti.risolvo.senza_analisi":
    "Nessuna analisi di una versione in esercizio: senza, non si può dire quante vulnerabilità ci siano.",
  "applicazione.terzeparti.risolvo.con_correzione": {
    one: "{count} ha una correzione a monte: si chiude quando il prodotto esce con i pacchetti aggiornati.",
    other: "{count} hanno una correzione a monte: si chiudono quando il prodotto esce con i pacchetti aggiornati.",
  },
  "applicazione.terzeparti.risolvo.senza_correzione": {
    one: "{count} non ha ancora una correzione.",
    other: "{count} non hanno ancora una correzione.",
  },
  "applicazione.terzeparti.risolvo.nota":
    "Finché la pipeline non analizza l'immagine proposta, Regia non può dire quante ne chiude un aggiornamento.",
  "applicazione.terzeparti.risolvo.di_cui": "di cui {elenco}",
  "applicazione.terzeparti.risolvo.critiche": { one: "{count} critica", other: "{count} critiche" },
  "applicazione.terzeparti.risolvo.alte": { one: "{count} alta", other: "{count} alte" },
  "applicazione.terzeparti.risolvo.altre": { one: "{count} di gravità minore", other: "{count} di gravità minore" },
  "applicazione.terzeparti.resta.titolo": "Cosa resta, e dove sta",
  "applicazione.terzeparti.resta.nessuna": "Non resta nessuna vulnerabilità da correggere.",
  "applicazione.terzeparti.resta.prime": "Da guardare per prime",
  "applicazione.terzeparti.resta.prime_spiega":
    "Quelle usate in attacchi nel mondo e le più gravi del prodotto stesso.",
  "applicazione.terzeparti.resta.sfruttata": "Usata in attacchi nel mondo",
  "applicazione.terzeparti.resta.sfruttata_title":
    "Nel catalogo KEV della CISA: qualcuno l'ha già usata in attacchi reali. Non vuol dire che sia successo a voi.",
  "applicazione.terzeparti.resta.corretta_in": "corretta in {version}",
  "applicazione.terzeparti.resta.senza_correzione": "senza correzione",
  "applicazione.terzeparti.resta.dove": "Dove stanno",
  "applicazione.terzeparti.resta.gruppo_product": "Il prodotto stesso",
  "applicazione.terzeparti.resta.gruppo_bundled": "Programmi inclusi nell'immagine",
  "applicazione.terzeparti.resta.gruppo_os": "Pacchetti del sistema dentro l'immagine",
  "applicazione.terzeparti.resta.gruppo_libraries": "Librerie incluse",
  "applicazione.terzeparti.resta.gruppo_libraries_tipo": "Librerie incluse ({tipo})",
  "applicazione.terzeparti.resta.tipo_altro": "altro",
  "applicazione.terzeparti.resta.sintesi_critiche": { one: "{count} critica", other: "{count} critiche" },
  "applicazione.terzeparti.resta.sintesi_alte": { one: "{count} alta", other: "{count} alte" },
  "applicazione.terzeparti.resta.sintesi_altre": {
    one: "{count} di gravità minore",
    other: "{count} di gravità minore",
  },
  "applicazione.terzeparti.resta.sintesi_kev": {
    one: "{count} usata in attacchi nel mondo",
    other: "{count} usate in attacchi nel mondo",
  },
  "applicazione.terzeparti.resta.sintesi_correzione": "{count} con correzione a monte",
  "applicazione.terzeparti.resta.pacchetto_conta": { one: "{count} vulnerabilità", other: "{count} vulnerabilità" },
  "applicazione.terzeparti.resta.altri_pacchetti": { one: "e un altro pacchetto", other: "e altri {count} pacchetti" },
  "applicazione.terzeparti.resta.tutte": "Tutte nella pagina Vulnerabilità",
  "applicazione.terzeparti.resta.come_si_correggono":
    "Queste vulnerabilità non si correggono da qui: si chiudono aggiornando il prodotto.",
  "applicazione.terzeparti.impatto.chiude": {
    one: "Con questo aggiornamento si chiude {count}{dettaglio}",
    other: "Con questo aggiornamento si chiudono {count}{dettaglio}",
  },
  "applicazione.terzeparti.impatto.non_chiude": "Con questo aggiornamento non si chiude nessuna vulnerabilità",
  "applicazione.terzeparti.impatto.compaiono": { one: "ne compare {count}", other: "ne compaiono {count}" },
  "applicazione.terzeparti.impatto.restano": { one: "ne resta {count}", other: "ne restano {count}" },
  "applicazione.terzeparti.impatto.nessuna_nuova": "non ne compare nessuna",
  "applicazione.terzeparti.impatto.dettaglio": " ({elenco})",
  "applicazione.terzeparti.impatto.critiche": { one: "{count} critica", other: "{count} critiche" },
  "applicazione.terzeparti.impatto.alte": { one: "{count} alta", other: "{count} alte" },
  "applicazione.terzeparti.impatto.analizzata": "Analizzata l'immagine {target}, {quando}.",
  "applicazione.terzeparti.impatto.analizzata_senza_immagine": "Analizzata {quando}.",
} satisfies Source;

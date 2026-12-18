// Certificazione del rilascio (pagina /change/$numero/certificazione) e impostazioni dei
// rilasci nella configurazione DevSecOps (chiusura con le parole chiave, sezioni).
import type { Source } from "../types";

export default {
  "releases.certificazione.preview": "Anteprima · dati modificabili",
  "releases.certificazione.issued": "Certificato emesso · versione {n}",
  "releases.certificazione.compare": "Confronta i dati attuali con la versione {n}",
  "releases.certificazione.scope":
    "Il confronto include rilasci, test eseguiti e falliti e numero di approvazioni registrate.",
  "releases.certificazione.unchanged": "Nessuna variazione in questi dati.",
  "releases.certificazione.added": "Aggiunto",
  "releases.certificazione.removed": "Rimosso",
  "releases.certificazione.compare.executed": "Test eseguiti",
  "releases.certificazione.compare.failed": "Test falliti",
  "releases.certificazione.compare.approvals": "Approvazioni registrate",
  // Pagina
  "releases.certificazione.crumb": "certificazione del rilascio",
  "releases.certificazione.titolo": "Certificazione del rilascio · {number}",
  "releases.certificazione.richiesta": "Richiesta {key}",
  "releases.certificazione.senzaRichiesta": "Nessuna richiesta collegata al change.",
  "releases.certificazione.verdetto.titolo": "Verdetto",
  "releases.certificazione.verdetto.clean": "Nessun rilievo nei dati raccolti.",
  "releases.certificazione.verdetto.findings": "Ci sono rilievi: da leggere prima di approvare.",
  "releases.certificazione.verdetto.incomplete": "Nessun rilievo, ma i dati sono incompleti.",
  "releases.certificazione.verdetto.nota":
    "Il verdetto riassume i dati di questo documento: non sostituisce l'approvazione del change.",
  "releases.certificazione.verdetto.manca.test_scope":
    "Verifica a quale versione e applicazione si riferiscono i test del change.",
  "releases.certificazione.verdetto.manca.incomplete_runs":
    "Ci sono prove senza un esito conclusivo. Verifica gli esiti e i casi non applicabili.",
  "releases.certificazione.verdetto.manca.tests":
    "Nessun esito di test per questo change: non vuol dire che i test siano passati.",
  "releases.certificazione.verdetto.manca.security": "Nessuna analisi di sicurezza dichiarata al rilascio.",
  "releases.certificazione.verdetto.r.tests_failed": { one: "{count} test fallito", other: "{count} test falliti" },
  "releases.certificazione.verdetto.r.tests_not_run": {
    one: "{count} test bloccato o non eseguito",
    other: "{count} test bloccati o non eseguiti",
  },
  "releases.certificazione.verdetto.r.defects_critical": {
    one: "{count} difetto critico aperto",
    other: "{count} difetti critici aperti",
  },
  "releases.certificazione.verdetto.r.defects_high": {
    one: "{count} difetto alto aperto",
    other: "{count} difetti alti aperti",
  },
  "releases.certificazione.verdetto.r.open_bugs": {
    one: "{count} bug o incidente del rilascio ancora aperto",
    other: "{count} bug o incidenti del rilascio ancora aperti",
  },
  "releases.certificazione.verdetto.r.cves_critical": {
    one: "{count} CVE critica dichiarata al rilascio",
    other: "{count} CVE critiche dichiarate al rilascio",
  },
  "releases.certificazione.verdetto.r.gate_failed": {
    one: "{count} decisione del gate negativa",
    other: "{count} decisioni del gate negative",
  },
  "releases.certificazione.verdetto.r.gate_overridden": {
    one: "{count} gate superato d'ufficio",
    other: "{count} gate superati d'ufficio",
  },
  "releases.certificazione.verdetto.r.sonar_failed": {
    one: "{count} controllo di qualità del codice fallito",
    other: "{count} controlli di qualità del codice falliti",
  },
  "releases.certificazione.statoVivo": "Dati dal vivo, letti il {when}.",
  "releases.certificazione.statoVersione": "Versione {n}, generata il {when} da {by}.",
  "releases.certificazione.statoVersioneAnonima": "Versione {n}, generata il {when}.",
  "releases.certificazione.impronta": "Impronta SHA-256 {hash}",
  "releases.certificazione.genera": "Genera la certificazione",
  "releases.certificazione.generazione": "Generazione…",
  "releases.certificazione.senzaRilasci": "Il change non ha ancora nessun rilascio: non c'è niente da certificare.",
  "releases.certificazione.stampa": "Stampa o salva in PDF",
  "releases.certificazione.copiaLink": "Copia il link",
  "releases.certificazione.linkCopiato": "Link copiato",
  "releases.certificazione.versioni": "Versione mostrata",
  "releases.certificazione.dalVivo": "Dal vivo",
  "releases.certificazione.versioneVoce": "v{n} · {when}",
  "releases.certificazione.evidenzaNonMappata":
    "Alla generazione non nasce un'evidenza GRC finché in {gate} non si mappa un controllo sulla sorgente «Certificazione del rilascio».",
  "releases.certificazione.evidenzaNonMappataLink": "Configurazione → Gate di rilascio",
  "releases.certificazione.evidenza": "Evidenza GRC {key}",
  "releases.certificazione.nonTrovato": "Change non trovato",
  "releases.certificazione.nonTrovatoTesto": "Il change {number} non esiste, oppure non hai il permesso di vederlo.",
  "releases.certificazione.versioneNonTrovata": "La versione {n} della certificazione di {number} non esiste.",
  "releases.certificazione.tornaDalVivo": "Mostra i dati dal vivo",
  "releases.certificazione.piede": "Certificazione del rilascio {number} · {stato} · stampata il {when}",
  "releases.certificazione.piedeVivo": "dati dal vivo",
  "releases.certificazione.piedeVersione": "versione {n}, SHA-256 {hash}",

  // Sezioni (titoli, anche nella configurazione)
  "releases.certificazione.sezione.change": "Change",
  "releases.certificazione.sezione.releases": "Versioni rilasciate",
  "releases.certificazione.sezione.items": "Elementi contenuti",
  "releases.certificazione.sezione.tests": "Test",
  "releases.certificazione.sezione.sonar": "Qualità del codice (Sonar)",
  "releases.certificazione.sezione.security": "Sicurezza al rilascio",
  "releases.certificazione.sezione.gate": "Gate e approvazioni",

  // Change
  "releases.certificazione.change.numero": "Numero",
  "releases.certificazione.change.alias": "Già noto come",
  "releases.certificazione.change.titolo": "Titolo",
  "releases.certificazione.change.richiesta": "Richiesta",
  "releases.certificazione.change.nessunTitolo": "Senza titolo",
  "releases.certificazione.sn.stato": "Stato in ServiceNow",
  "releases.certificazione.sn.stato.new": "Nuova",
  "releases.certificazione.sn.stato.assess": "Valutazione",
  "releases.certificazione.sn.stato.authorize": "Autorizzazione",
  "releases.certificazione.sn.stato.scheduled": "Pianificata",
  "releases.certificazione.sn.stato.implement": "In implementazione",
  "releases.certificazione.sn.stato.review": "Revisione",
  "releases.certificazione.sn.stato.closed": "Chiusa",
  "releases.certificazione.sn.stato.canceled": "Annullata",
  "releases.certificazione.sn.approvazione": "Approvazione",
  "releases.certificazione.sn.approvazione.notRequested": "non richiesta",
  "releases.certificazione.sn.approvazione.requested": "richiesta, in attesa",
  "releases.certificazione.sn.approvazione.approved": "approvata",
  "releases.certificazione.sn.approvazione.rejected": "respinta",
  "releases.certificazione.sn.tipo": "Tipo",
  "releases.certificazione.sn.pianificata": "Finestra pianificata",
  "releases.certificazione.sn.effettiva": "Finestra effettiva",
  "releases.certificazione.sn.finestra": "dal {from} al {to}",
  "releases.certificazione.sn.finestraDal": "dal {from}",
  "releases.certificazione.sn.finestraAl": "fino al {to}",
  "releases.certificazione.sn.record": "ServiceNow",
  "releases.certificazione.sn.apri": "Apri in ServiceNow",

  // Rilasci
  "releases.certificazione.rilasci.servizio": "Servizio",
  "releases.certificazione.rilasci.versione": "Versione",
  "releases.certificazione.rilasci.ambiente": "Ambiente",
  "releases.certificazione.rilasci.data": "Data",
  "releases.certificazione.rilasci.apri": "Apri il rilascio",
  "releases.certificazione.rilasci.nessuno": "Nessun rilascio collegato al change.",

  // Elementi
  "releases.certificazione.elementi.new": "Novità",
  "releases.certificazione.elementi.fix": "Correzioni",
  "releases.certificazione.elementi.other": "Altro",
  "releases.certificazione.elementi.nessuno": "Nessun elemento citato dai commit dei rilasci.",
  "releases.certificazione.elementi.nascosti": {
    one: "{count} elemento non visibile",
    other: "{count} elementi non visibili",
  },

  // Test
  "releases.certificazione.test.totali":
    "Eseguiti {executed} · superati {passed} · falliti {failed} · bloccati {blocked} · non eseguiti {not_run}",
  "releases.certificazione.test.vuoto":
    "Nessun ciclo di test collegato a questo change: collega un ciclo dai cicli di test indicando il numero del change. Gli esiti della pipeline compaiono da soli.",
  "releases.certificazione.test.vaiCicli": "Vai ai cicli di test",
  "releases.certificazione.test.origine.pipeline": "pipeline",
  "releases.certificazione.test.origine.alm": "ALM",
  "releases.certificazione.test.origine.native": "test management",
  "releases.certificazione.esito.passed": "superato",
  "releases.certificazione.esito.failed": "fallito",
  "releases.certificazione.esito.skipped": "saltato",
  "releases.certificazione.esito.not_run": "non eseguito",
  "releases.certificazione.dettaglio": "Dettaglio",
  "releases.certificazione.test.pianificati": "pianificati {n}",
  "releases.certificazione.test.bloccati": "bloccati {n}",
  "releases.certificazione.test.nonEseguiti": "non eseguiti {n}",
  "releases.certificazione.test.saltati": "saltati {n}",
  "releases.certificazione.test.apriAlm": "apri in ALM",
  "releases.certificazione.difetti.titolo": "Difetti aperti",
  "releases.certificazione.difetti.critical": "critici {n}",
  "releases.certificazione.difetti.high": "alti {n}",
  "releases.certificazione.difetti.medium": "medi {n}",
  "releases.certificazione.difetti.low": "bassi {n}",
  "releases.certificazione.difetti.unknown": "senza gravità {n}",
  "releases.certificazione.difetti.altri": {
    one: "e {count} altro non elencato",
    other: "e altri {count} non elencati",
  },

  // Sonar
  "releases.certificazione.sonar.vuoto": "Nessun controllo di Sonar sui rilasci del change.",

  // Sicurezza
  "releases.certificazione.cve": "critiche {c} · alte {h} · medie {m} · basse {l}",
  "releases.certificazione.cve.nonDichiarate": "CVE non dichiarate al rilascio",
  "releases.certificazione.sicurezza.vuoto": "Nessun rilascio, nessun dato di sicurezza.",

  // Gate e approvazioni
  "releases.certificazione.gate.decisioni": "Decisioni del gate",
  "releases.certificazione.gate.pass": "via libera",
  "releases.certificazione.gate.warn": "con avvisi",
  "releases.certificazione.gate.fail": "bloccato",
  "releases.certificazione.gate.override": "superato con override",
  "releases.certificazione.gate.vuoto": "Nessuna decisione del gate per queste versioni.",
  "releases.certificazione.approvazioni": "Approvazioni dichiarate",
  "releases.certificazione.approvazioni.richiesta": "richiesta da {name}",
  "releases.certificazione.approvazioni.approvata": "approvata da {name}",
  "releases.certificazione.approvazioni.approvataIl": "approvata da {name} il {when}",
  "releases.certificazione.approvazioni.nessuna": "nessuna approvazione dichiarata",
  "releases.certificazione.approvazioni.vuoto": "Nessun rilascio, nessuna approvazione.",

  // Mappatura delle evidenze (Configurazione → Gate di rilascio)
  "releases.certificazione.sorgente": "Certificazione del rilascio generata",

  // Impostazioni dei rilasci (Configurazione → DevSecOps)
  "releases.certificazione.impostazioni.titolo": "Rilasci",
  "releases.certificazione.impostazioni.solaLettura":
    "Le impostazioni dei rilasci le cambia chi configura il catalogo o l'amministratore.",
  "releases.certificazione.impostazioni.chiusura": "Chiudi gli elementi citati con fixes, closes o resolves nei commit",
  "releases.certificazione.impostazioni.chiusuraAiuto":
    "Spenta per default. Un commit del branch predefinito con «fixes HL-12» sposta l'elemento nella fase finale solo se il suo processo lo consente; altrimenti lascia una nota nella storia dell'elemento.",
  "releases.certificazione.impostazioni.eccezioni": "Eccezioni per spazio",
  "releases.certificazione.impostazioni.eccezioniAiuto": "Uno spazio senza riga segue l'impostazione generale.",
  "releases.certificazione.impostazioni.nessunaEccezione":
    "Nessuna eccezione: tutti gli spazi seguono l'impostazione generale.",
  "releases.certificazione.impostazioni.spazio": "Chiave dello spazio",
  "releases.certificazione.impostazioni.chiudeSpazio": "Chiusura con le parole chiave in {key}",
  "releases.certificazione.impostazioni.si": "sì, chiude",
  "releases.certificazione.impostazioni.no": "no, non chiude",
  "releases.certificazione.impostazioni.aggiungiSpazio": "Aggiungi uno spazio",
  "releases.certificazione.impostazioni.togliSpazio": "Togli l'eccezione di {key}",
  "releases.certificazione.impostazioni.togli": "Togli",
  "releases.certificazione.impostazioni.sezioni": "Sezioni della certificazione",
  "releases.certificazione.impostazioni.sezioniAiuto":
    "Le sezioni spente non compaiono nella certificazione; le frecce cambiano l'ordine.",
  "releases.certificazione.impostazioni.su": "Sposta in su {name}",
  "releases.certificazione.impostazioni.giu": "Sposta in giù {name}",
  "releases.certificazione.impostazioni.salva": "Salva",
  "releases.certificazione.impostazioni.salvato": "Salvato",
} satisfies Source;

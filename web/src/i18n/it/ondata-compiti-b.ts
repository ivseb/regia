// Verifica per compiti, tema «Rilasci» (ondata B): elenco dei rilasci, «Pianifica un rilascio»,
// elementi aggiunti e tolti a mano, da dove arriva il rilascio, certificazione senza permesso o con
// dati mancanti, azioni nella riga del motivo del gate. Server: devsecops/plans.go; docs/rilasci.md.
import type { Source } from "../types";

export default {
  "ondata.rilasci.titolo": "Rilasci",
  "ondata.rilasci.titolo_pianificato": "{nome} (pianificato)",
  "ondata.rilasci.tutti": "Tutti i rilasci",
  "ondata.rilasci.pianifica": "Pianifica un rilascio",
  "ondata.rilasci.elenco": "Elenco dei rilasci",
  "ondata.rilasci.conteggio": { one: "{count} rilascio", other: "{count} rilasci" },
  "ondata.rilasci.vuoto": "Nessun rilascio con questi filtri. I rilasci arrivano dalla pipeline o si pianificano qui.",
  "ondata.rilasci.troncato": "Sono mostrati i 200 più recenti: restringi con i filtri.",
  "ondata.rilasci.ruolo.amministratore": "l'amministratore dell'organizzazione",

  // Chi crea un rilascio e da dove
  "ondata.rilasci.chi.titolo": "Chi crea un rilascio e da dove",
  "ondata.rilasci.chi.pipeline":
    "Dalla pipeline: quando la pipeline di rilascio dichiara un deploy (con un token del ruolo «Pipeline»), il rilascio compare qui da solo, con gli elementi citati nei messaggi di commit.",
  "ondata.rilasci.chi.pianificato":
    "Da qui: chi ha il ruolo «Release manager» pianifica il rilascio prima, con la versione, l'applicazione (o più applicazioni di un asset), il change o la richiesta e la data, e gli aggiunge gli elementi a mano. Quando la pipeline dichiara la stessa versione, il rilascio si aggancia a quello pianificato.",
  "ondata.rilasci.chi.senza_ruolo":
    "Non hai il ruolo «Release manager», quindi qui puoi solo consultare. Il ruolo lo concede {nomi}.",

  // Filtri e tabella
  "ondata.rilasci.filtro.change": "Change o richiesta",
  "ondata.rilasci.filtro.change_esempio": "es. CHG0045120 o DEM-12",
  "ondata.rilasci.filtro.ambiente": "Ambiente",
  "ondata.rilasci.filtro.tutti": "Tutti",
  "ondata.rilasci.filtro.stato": "Stato",
  "ondata.rilasci.filtro.tutti_attivi": "Tutti, tranne gli annullati",
  "ondata.rilasci.stato.planned": "Pianificato",
  "ondata.rilasci.stato.released": "Rilasciato",
  "ondata.rilasci.stato.production": "In produzione",
  "ondata.rilasci.stato.cancelled": "Annullato",
  "ondata.rilasci.col.versione": "Versione",
  "ondata.rilasci.col.applicazione": "Applicazione o spazio",
  "ondata.rilasci.col.ambiente": "Ambiente",
  "ondata.rilasci.col.stato": "Stato",
  "ondata.rilasci.col.data": "Data",
  "ondata.rilasci.col.change": "Change e richiesta",
  "ondata.rilasci.col.a_mano": "Elementi a mano",
  "ondata.rilasci.previsto": "previsto il {data}",
  "ondata.rilasci.senza_data": "senza data prevista",

  // Pianifica un rilascio
  "ondata.rilasci.piano.aiuto":
    "Stessa forma dei rilasci della pipeline. Servono la versione e l'applicazione (oppure lo spazio del team); change, richiesta e data si indicano qui. Con la sola richiesta, il numero del change è la sua chiave.",
  "ondata.rilasci.piano.versione": "Nome o versione",
  "ondata.rilasci.piano.versione_esempio": "es. 2.4.0 o Rilascio di dicembre",
  "ondata.rilasci.piano.data": "Data prevista",
  "ondata.rilasci.piano.applicazione": "Applicazione",
  "ondata.rilasci.piano.cerca_applicazione": "Cerca l'applicazione per nome…",
  "ondata.rilasci.piano.spazio": "Oppure lo spazio del team",
  "ondata.rilasci.piano.nessuna": "Nessuna",
  "ondata.rilasci.piano.nessuno": "Nessuno",
  "ondata.rilasci.piano.richiesta": "Richiesta collegata",
  "ondata.rilasci.piano.change": "Numero di change",
  "ondata.rilasci.piano.change_esempio": "es. CHG0045120 (facoltativo)",
  "ondata.rilasci.piano.ambiente": "Ambiente",
  "ondata.rilasci.piano.ambiente_produzione": "Produzione (predefinito)",
  "ondata.rilasci.piano.aggancio":
    "Quando la pipeline dichiara la stessa versione in questo ambiente, il rilascio si aggancia a questo.",
  "ondata.rilasci.piano.conferma": "Pianifica",
  "ondata.rilasci.piano.in_corso": "Pianifico…",
  "ondata.rilasci.piano.serve_ambito": "Indica l'applicazione o lo spazio.",

  // Pagina del rilascio pianificato
  "ondata.rilasci.pianificato_da": "Pianificato da {nome} il {quando}.",
  "ondata.rilasci.pianificato_il": "Pianificato il {quando}.",
  "ondata.rilasci.aggancio":
    "Quando la pipeline dichiara la versione {versione} in {ambiente}, il rilascio si aggancia a questo e tiene gli elementi aggiunti a mano.",
  "ondata.rilasci.annullato_da": "Annullato da {nome} il {quando}: {motivo}",
  "ondata.rilasci.annulla": "Annulla il rilascio pianificato",
  "ondata.rilasci.annulla_motivo": "Perché lo annulli",
  "ondata.rilasci.annulla_conferma": "Annulla il rilascio",
  "ondata.rilasci.note_pianificato": "Pianificato in {ambiente} per il {data}.",

  // Da dove arriva il rilascio
  "ondata.rilasci.provenienza.titolo": "Da dove arriva",
  "ondata.rilasci.provenienza.pipeline": "Portato in {ambiente} dalla pipeline il {data}.",
  "ondata.rilasci.provenienza.inviato_da": "L'ha inviato a Regia il token di {nome}.",
  "ondata.rilasci.provenienza.esecuzione": "Apri l'esecuzione della pipeline",
  "ondata.rilasci.provenienza.pull_request": "Apri la pull request",
  "ondata.rilasci.provenienza.change_esterno": "Apri il change {numero} in ServiceNow",
  "ondata.rilasci.provenienza.dichiarato":
    "Dichiarato dalla pipeline, non verificato da Regia: richiesto da {richiesto}, approvato da {approvato} il {quando}.",
  "ondata.rilasci.provenienza.senza_change": "La pipeline non ha indicato un change.",
  "ondata.rilasci.provenienza.da_piano": "Era stato pianificato da {nome}; si è agganciato il {quando}.",

  // Elementi a mano
  "ondata.rilasci.elementi.aggiungi": "Aggiungi elementi",
  "ondata.rilasci.elementi.senza_ruolo":
    "Gli elementi entrano dai commit che citano la chiave. Per aggiungerli o toglierli a mano serve il ruolo «Release manager»: lo concede {nomi}.",
  "ondata.rilasci.elementi.aiuto":
    "Cerca l'elemento per nome e scrivi perché entra nel rilascio: resta scritto, con il tuo nome, nel rilascio e nel registro di audit.",
  "ondata.rilasci.elementi.elemento": "Elemento",
  "ondata.rilasci.elementi.cerca": "Cerca per nome o per chiave…",
  "ondata.rilasci.elementi.motivo": "Perché entra nel rilascio",
  "ondata.rilasci.elementi.motivo_esempio": "es. il commit non citava la chiave",
  "ondata.rilasci.elementi.conferma": "Aggiungi",
  "ondata.rilasci.elementi.chiudi": "Chiudi",
  "ondata.rilasci.elementi.aggiunto": "Aggiunto: {elemento}.",
  "ondata.rilasci.elementi.a_mano": "aggiunto a mano da {nome} il {data}: «{motivo}»",
  "ondata.rilasci.elementi.togli": "Togli",
  "ondata.rilasci.elementi.togli_motivo": "Perché lo togli",
  "ondata.rilasci.elementi.togli_conferma": "Togli dal rilascio",

  // Certificazione
  "ondata.rilasci.cert.manca_elementi": "nessun elemento nel rilascio",
  "ondata.rilasci.cert.manca_richiesta": "nessuna richiesta collegata al change",
  "ondata.rilasci.cert.conferma_titolo": "Generare la certificazione così?",
  "ondata.rilasci.cert.conferma_testo":
    "La versione generata resta com'è, con la sua impronta: chi la legge vedrà quello che manca. Puoi prima aggiungere gli elementi dalla pagina del rilascio o collegare la richiesta qui sopra.",
  "ondata.rilasci.cert.genera_comunque": "Genera lo stesso",
  "ondata.rilasci.cert.senza_ruolo":
    "Per generare la certificazione serve il ruolo «Release manager» (o la configurazione del DevSecOps). Il ruolo lo concede {nomi}.",
  "ondata.rilasci.cert.a_mano": "aggiunto a mano da {nome}",

  // Gate di rilascio: l'azione nella riga del motivo «Change autorizzato»
  "ondata.rilasci.gate.change_senza_richiesta": "Il change {numero} non ha una richiesta.",
  "ondata.rilasci.gate.pianifica": "Pianifica il rilascio con il change",
  "ondata.rilasci.gate.apri_rilascio": "Apri il rilascio",
} satisfies Source;

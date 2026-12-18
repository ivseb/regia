// Testi dei gruppi di chiavi «releases.manage.», «releases.noChangeLinked.».
import type { Source } from "../types";

export default {
  "releases.manage.titolo": "Rilasci",
  "releases.manage.titolo_pianificato": "{nome} (pianificato)",
  "releases.manage.tutti": "Tutti i rilasci",
  "releases.manage.pianifica": "Pianifica un rilascio",
  "releases.manage.elenco": "Elenco dei rilasci",
  "releases.manage.conteggio": { one: "{count} rilascio", other: "{count} rilasci" },
  "releases.manage.vuoto": "Nessun rilascio con questi filtri. I rilasci arrivano dalla pipeline o si pianificano qui.",
  "releases.manage.troncato": "Sono mostrati i 200 più recenti: restringi con i filtri.",
  "releases.manage.ruolo.amministratore": "l'amministratore dell'organizzazione",

  // Chi crea un rilascio e da dove
  "releases.manage.chi.titolo": "Chi crea un rilascio e da dove",
  "releases.manage.chi.pipeline":
    "Dalla pipeline: quando la pipeline di rilascio dichiara un deploy (con un token del ruolo «Pipeline»), il rilascio compare qui da solo, con gli elementi citati nei messaggi di commit.",
  "releases.manage.chi.pianificato":
    "Da qui: chi ha il ruolo «Release manager» pianifica il rilascio prima, con la versione, l'applicazione (o più applicazioni di un asset), il change o la richiesta e la data, e gli aggiunge gli elementi a mano. Quando la pipeline dichiara la stessa versione, il rilascio si aggancia a quello pianificato.",
  "releases.manage.chi.senza_ruolo":
    "Non hai il ruolo «Release manager», quindi qui puoi solo consultare. Il ruolo lo concede {nomi}.",

  // Filtri e tabella
  "releases.manage.filtro.change": "Change o richiesta",
  "releases.manage.filtro.change_esempio": "es. CHG0045120 o DEM-12",
  "releases.manage.filtro.ambiente": "Ambiente",
  "releases.manage.filtro.tutti": "Tutti",
  "releases.manage.filtro.stato": "Stato",
  "releases.manage.filtro.tutti_attivi": "Tutti, tranne gli annullati",
  "releases.manage.stato.planned": "Pianificato",
  "releases.manage.stato.released": "Rilasciato",
  "releases.manage.stato.production": "In produzione",
  "releases.manage.stato.cancelled": "Annullato",
  "releases.manage.col.versione": "Versione",
  "releases.manage.col.applicazione": "Applicazione o spazio",
  "releases.manage.col.ambiente": "Ambiente",
  "releases.manage.col.stato": "Stato",
  "releases.manage.col.data": "Data",
  "releases.manage.col.change": "Change e richiesta",
  "releases.manage.col.a_mano": "Elementi a mano",
  "releases.manage.previsto": "previsto il {data}",
  "releases.manage.senza_data": "senza data prevista",

  // Pianifica un rilascio
  "releases.manage.piano.aiuto":
    "Stessa forma dei rilasci della pipeline. Servono la versione e l'applicazione (oppure lo spazio del team); change, richiesta e data si indicano qui. Con la sola richiesta, il numero del change è la sua chiave.",
  "releases.manage.piano.versione": "Nome o versione",
  "releases.manage.piano.versione_esempio": "es. 2.4.0 o Rilascio di dicembre",
  "releases.manage.piano.data": "Data prevista",
  "releases.manage.piano.applicazione": "Applicazione",
  "releases.manage.piano.cerca_applicazione": "Cerca l'applicazione per nome…",
  "releases.manage.piano.spazio": "Oppure lo spazio del team",
  "releases.manage.piano.nessuna": "Nessuna",
  "releases.manage.piano.nessuno": "Nessuno",
  "releases.manage.piano.richiesta": "Richiesta collegata",
  "releases.manage.piano.change": "Numero di change",
  "releases.manage.piano.change_esempio": "es. CHG0045120 (facoltativo)",
  "releases.manage.piano.ambiente": "Ambiente",
  "releases.manage.piano.ambiente_produzione": "Produzione (predefinito)",
  "releases.manage.piano.aggancio":
    "Quando la pipeline dichiara la stessa versione in questo ambiente, il rilascio si aggancia a questo.",
  "releases.manage.piano.conferma": "Pianifica",
  "releases.manage.piano.in_corso": "Pianifico…",
  "releases.manage.piano.serve_ambito": "Indica l'applicazione o lo spazio.",

  // Pagina del rilascio pianificato
  "releases.manage.pianificato_da": "Pianificato da {nome} il {quando}.",
  "releases.manage.pianificato_il": "Pianificato il {quando}.",
  "releases.manage.aggancio":
    "Quando la pipeline dichiara la versione {versione} in {ambiente}, il rilascio si aggancia a questo e tiene gli elementi aggiunti a mano.",
  "releases.manage.annullato_da": "Annullato da {nome} il {quando}: {motivo}",
  "releases.manage.annulla": "Annulla il rilascio pianificato",
  "releases.manage.annulla_motivo": "Perché lo annulli",
  "releases.manage.annulla_conferma": "Annulla il rilascio",
  "releases.manage.note_pianificato": "Pianificato in {ambiente} per il {data}.",

  // Da dove arriva il rilascio
  "releases.manage.provenienza.titolo": "Da dove arriva",
  "releases.manage.provenienza.pipeline": "Portato in {ambiente} dalla pipeline il {data}.",
  "releases.manage.provenienza.inviato_da": "L'ha inviato a Regia il token di {nome}.",
  "releases.manage.provenienza.esecuzione": "Apri l'esecuzione della pipeline",
  "releases.manage.provenienza.pull_request": "Apri la pull request",
  "releases.manage.provenienza.change_esterno": "Apri il change {numero} in ServiceNow",
  "releases.manage.provenienza.dichiarato":
    "Dichiarato dalla pipeline, non verificato da Regia: richiesto da {richiesto}, approvato da {approvato} il {quando}.",
  "releases.manage.provenienza.senza_change": "La pipeline non ha indicato un change.",
  "releases.manage.provenienza.da_piano": "Era stato pianificato da {nome}; si è agganciato il {quando}.",

  // Elementi a mano
  "releases.manage.elementi.aggiungi": "Aggiungi elementi",
  "releases.manage.elementi.senza_ruolo":
    "Gli elementi entrano dai commit che citano la chiave. Per aggiungerli o toglierli a mano serve il ruolo «Release manager»: lo concede {nomi}.",
  "releases.manage.elementi.aiuto":
    "Cerca l'elemento per nome e scrivi perché entra nel rilascio: resta scritto, con il tuo nome, nel rilascio e nel registro di audit.",
  "releases.manage.elementi.elemento": "Elemento",
  "releases.manage.elementi.cerca": "Cerca per nome o per chiave…",
  "releases.manage.elementi.motivo": "Perché entra nel rilascio",
  "releases.manage.elementi.motivo_esempio": "es. il commit non citava la chiave",
  "releases.manage.elementi.conferma": "Aggiungi",
  "releases.manage.elementi.chiudi": "Chiudi",
  "releases.manage.elementi.aggiunto": "Aggiunto: {elemento}.",
  "releases.manage.elementi.a_mano": "aggiunto a mano da {nome} il {data}: «{motivo}»",
  "releases.manage.elementi.togli": "Togli",
  "releases.manage.elementi.togli_motivo": "Perché lo togli",
  "releases.manage.elementi.togli_conferma": "Togli dal rilascio",

  // Certificazione
  "releases.manage.cert.manca_elementi": "nessun elemento nel rilascio",
  "releases.manage.cert.manca_richiesta": "nessuna richiesta collegata al change",
  "releases.manage.cert.conferma_titolo": "Generare la certificazione così?",
  "releases.manage.cert.conferma_testo":
    "La versione generata resta com'è, con la sua impronta: chi la legge vedrà quello che manca. Puoi prima aggiungere gli elementi dalla pagina del rilascio o collegare la richiesta qui sopra.",
  "releases.manage.cert.genera_comunque": "Genera lo stesso",
  "releases.manage.cert.senza_ruolo":
    "Per generare la certificazione serve il ruolo «Release manager» (o la configurazione del DevSecOps). Il ruolo lo concede {nomi}.",
  "releases.manage.cert.a_mano": "aggiunto a mano da {nome}",

  // Gate di rilascio: l'azione nella riga del motivo «Change autorizzato»
  "releases.manage.gate.change_senza_richiesta": "Il change {numero} non ha una richiesta.",
  "releases.manage.gate.pianifica": "Pianifica il rilascio con il change",
  "releases.manage.gate.apri_rilascio": "Apri il rilascio",

  // Configurazione → DevSecOps, change recenti: la richiesta per nome (Devsecops.tsx).
  "releases.noChangeLinked.nessuna": "Nessuna richiesta",
} satisfies Source;

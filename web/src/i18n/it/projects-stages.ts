// Progetti, fasi del piano e cancelli di approvazione: menu per fase, «+ Fase», richiesta del cancello.
import type { Source } from "../types";

export default {
  "projects.governance.review": "Verifica indipendente",
  "projects.governance.reviewRule":
    "Basta una firma. Sono esclusi il richiedente, gli esecutori della fase e chi ha già firmato. Dai passi successivi al primo è escluso anche il gruppo che attesta il lavoro.",
  "projects.governance.reviewAdded": "{rule} · Passo {n} con verifica indipendente.",
  "projects.governance.reviewRemoved": "{rule} · Verifica indipendente rimossa dal passo {n}.",
  "projects.governance.omitted": "Esclusi per partecipazione al lavoro · {n}",
  "projects.governance.oneLeft": "Una sola persona disponibile",

  "projects.governance.phase": "Fase del piano",
  "projects.governance.authorized": "Change di produzione già autorizzato",
  "projects.governance.approvedChange":
    "Il change associato al rilascio in produzione è già autorizzato. Resta la verifica di questa fase.",
  "projects.governance.policyHint":
    "La prima regola applicabile decide chi firma. Metti i casi specifici prima di quelli generali. Una fase rinominata mantiene il nome originale per la scelta della regola.",
  "projects.governance.addPhase": "Aggiungi una regola per fase",
  "projects.governance.newPhase": "Scegli una fase",
  "projects.governance.up": "Sposta prima la regola {n}",
  "projects.governance.down": "Sposta dopo la regola {n}",
  "projects.governance.original": "Regola della fase originale «{name}»",
  "projects.governance.details": "Vedi chi firma per {name}",
  "projects.governance.evidence":
    "Per il Deployment il change risulta autorizzato solo con un’unica richiesta collegata, un solo change autorizzato senza condizioni aperte e un unico rilascio in produzione pianificato e valido.",
  "projects.governance.groupOne": "Basta una firma del gruppo",
  "projects.governance.stage": "Passo {n} di {total}",

  "projects.governance.or": "oppure",

  "projects.governance.eligible": "Può firmare",
  "projects.governance.uncovered":
    "Nessuna firma personale disponibile. Verifica la seduta dell’organo o contatta chi gestisce l’iter.",

  "projects.governance.changeManager": "Change manager",

  "projects.mandati.title": "Copertura e responsabilità",
  "projects.mandati.description":
    "L’amministratore dell’organizzazione mantiene tutti i poteri. Il riesame è successivo e riguarda solo questa organizzazione.",
  "projects.mandati.teams": "Gruppi senza persone attive",
  "projects.mandati.bodies": "Organi senza margine sul quorum",
  "projects.mandati.signers": "Firme nominali senza supplenza",
  "projects.mandati.reviews": "Interventi da riesaminare",
  "projects.mandati.open": "Apri controlli",
  "projects.mandati.close": "Nascondi controlli",
  "projects.mandati.rules": "Regole dell’organizzazione",
  "projects.mandati.guidance":
    "Risolvi le carenze di copertura prima di attivare i vincoli. Le regole si applicano alle nuove operazioni. Verifica gli incarichi delle persone in Persone e accessi.",
  "projects.mandati.mandates":
    "Richiedi permessi espliciti per pianificazione globale, configurazione DevSecOps e amministrazione requisiti",
  "projects.mandati.coverage":
    "Verifica firme indipendenti e quorum all’invio. Controlla i destinatari fissi alla pubblicazione dell’iter",
  "projects.mandati.independent_reviews": "Separa chi compila da chi decide la valutazione",
  "projects.mandati.controlled_docs": "Richiedi autore, revisore e firmatario distinti per i documenti controllati",
  "projects.mandati.independent_bia": "Separa preparazione e firma della BIA per versione",
  "projects.mandati.benefits": "Invia le nuove misure dei benefici alla firma dello sponsor in Approvazioni",
  "projects.mandati.config_reason":
    "Chiedi il motivo della pubblicazione amministrativa diretta di modifiche sensibili",
  "projects.mandati.save": "Salva regole",
  "projects.mandati.review": "Registra riesame",
  "projects.mandati.note": "Motivazione o esito del riesame",
  "projects.mandati.mine": "Serve un altro amministratore per il riesame.",
  "projects.mandati.done": "Operazione registrata",
  "projects.mandati.teamHelp":
    "Verifica gli incarichi collegati. Chiedi al responsabile dell’area di indicare un titolare o una sostituzione valida.",
  "projects.mandati.bodyHelp":
    "Si contano i votanti attivi, inclusi i gruppi. Il margine simula un’assenza. Le presenze effettive si verificano in seduta.",
  "projects.mandati.namedHelp":
    "Supplenze in corso, escluse le persone già nominate dal medesimo iter. Le deleghe si gestiscono dalla scheda della persona.",
  "projects.mandati.none": "Nessuna voce da verificare",
  "projects.mandati.other": "Almeno un votante in comune con",
  "projects.mandati.active": "Persone attive",
  "projects.mandati.voters": "Votanti",
  "projects.mandati.uses": "Incarichi collegati",
  "projects.mandati.oversight": "Responsabilità di configurazione con meno di due titolari attivi",
  "projects.mandati.tom": "Programma, stream e progetto",
  "projects.mandati.install": "Prepara gli incarichi TOM",
  "projects.mandati.prepared": "Incarichi TOM disponibili",
  "projects.mandati.matrix":
    "Il catalogo distingue Compliance per le domande e per i controlli, referente rischi e organo deliberante. La preparazione conserva i nomi personalizzati. Le persone vanno nominate separatamente.",
  "projects.mandati.program": "Programma · OPS HUB coordina. Il referente OPS segue il programma.",
  "projects.mandati.stream": "Stream · il PM OPS coordina il lavoro dello stream. Il PM governa il piano di progetto.",
  "projects.mandati.service":
    "Applicazione · il referente IT segue gli aspetti tecnici. Il titolare del dato misura il beneficio. Il responsabile in esercizio accetta il passaggio.",
  "projects.mandati.implicit": "Questo ruolo concede anche",
  "projects.mandati.separate": "Da assegnare separatamente",
  "projects.mandati.plan": "Pianificazione di tutti i progetti",
  "projects.mandati.dev": "Configurazione DevSecOps",
  "projects.mandati.req": "Amministrazione requisiti",
  "projects.mandati.biaCombined":
    "Il ruolo comprende sia la scrittura sia la firma delle BIA. Verifica la regola di indipendenza.",

  "projects.governance.threshold":
    "Applicazione immediata fino a {amount} {cur} inclusi. Nessun passo di firma per questo importo.",
  "projects.governance.noSign": "La regola applicabile non richiede firme.",
  "projects.governance.conflict":
    "Hai partecipato alla compilazione. Per la decisione serve un altro valutatore abilitato. In assenza di alternative contatta il responsabile del team.",
  "projects.governance.bia": "Hai preparato questa versione. Per l’approvazione serve una firma indipendente.",
  "projects.governance.docs":
    "La stessa persona compare tra revisori e firmatari. Separa gli incarichi per questa versione e scegli persone diverse dall’autore.",
  "projects.governance.author":
    "Indica chi conosce la fonte del dato. La decisione spetta a una persona diversa da chi registra il risultato.",
  "projects.governance.approval": "Apri le approvazioni per la verifica del beneficio",
  "projects.governance.measured": "Hai registrato la misura. La decisione spetta a un altro firmatario.",
  "projects.governance.window": "Responsabilità nella finestra di rilascio",
  "projects.governance.count": "{n} su 4 coperti",
  "projects.governance.backup": "Supplente",
  "projects.governance.reserve": "Con supplente attivo",
  "projects.governance.noBackup": "Senza supplente attivo",
  "projects.governance.unset": "Da nominare",
  "projects.governance.owner": "Gestore versione",
  "projects.governance.executor": "Esecutore",
  "projects.governance.acceptance": "Accettazione in esercizio",
  "projects.governance.authorizer": "Autorizzazione",
  "projects.governance.source": "Dal change",
  "projects.governance.oper": "Esercizio",
  "projects.governance.record": "Salva incarico",
  "projects.governance.advice":
    "Gli incarichi organizzano il lavoro nella finestra. Per firmare servono l’iter previsto o una delega valida.",
  "projects.governance.distinct": "Verifica il cumulo di incarichi prima della finestra.",
  "projects.governance.manifest":
    "La distinta esclude la voce. Chiedi la rettifica alla pipeline o una verifica d’ufficio motivata.",

  "projects.governance.locked": "Fase protetta",
  "projects.governance.help":
    "Il piano è consolidato. Gestisci le attività e chiedi le firme. Per cambiare la struttura, proponi una variazione del piano.",
  "projects.governance.noMandate": "La struttura del piano è riservata a chi ha un incarico di pianificazione.",
  "projects.governance.missing": "Nessun iter applicabile. Segnalalo a chi configura le approvazioni.",
  "projects.governance.blocked":
    "Firme indipendenti o quorum insufficienti. Chiedi al responsabile dell’iter o a chi amministra l’organizzazione di verificare le supplenze.",
  "projects.governance.body": "Organo",
  "projects.governance.role": "Incarico",
  "projects.governance.member": "Persona",
  "projects.governance.group": "Gruppo",
  "projects.governance.quorum": "Quorum {n}",
  "projects.governance.sub": "Supplenti",
  "projects.governance.excluded": "Richiedente escluso",
  "projects.governance.exception": "Richiedi deroga",
  "projects.governance.explain":
    "Motivo e impatto. La deroga vale per questo passaggio. Fino alla decisione restano validi il cancello e i requisiti documentali.",
  "projects.governance.submit": "Invia al medesimo iter di firma",
  "projects.governance.waiver": "Deroga",
  "projects.governance.either": "Una firma",
  "projects.governance.all": "Tutti i titolari",

  "projects.fasi.title": "Fasi e cancelli",
  "projects.fasi.help":
    "Le fasi raggruppano il piano. Un cancello chiede un'approvazione prima di passare alla fase successiva.",
  "projects.fasi.none": "Il progetto non ha fasi: aggiungine una per raggruppare il piano.",
  "projects.fasi.add": "+ Fase",
  "projects.fasi.addTitle": "Nuova fase",
  "projects.fasi.name": "Nome della fase",
  "projects.fasi.addGo": "Aggiungi la fase",
  "projects.fasi.gateToggle": "Serve un'approvazione per passare alla fase successiva",
  "projects.fasi.menu": "Modifica",
  "projects.fasi.menuAria": "Modifica la fase {name}",
  "projects.fasi.menuTitle": "Fase «{name}»",
  "projects.fasi.rename": "Salva il nome",
  "projects.fasi.moveUp": "Sposta prima",
  "projects.fasi.moveDown": "Sposta dopo",
  "projects.fasi.delete": "Elimina la fase",
  "projects.fasi.deleteConfirm": "Sì, elimina",
  "projects.fasi.deleteHint": "Le voci della fase restano nel piano, senza fase.",
  "projects.fasi.deleteHintPending":
    "Le voci della fase restano nel piano, senza fase. L'approvazione del cancello in corso viene annullata.",
  "projects.fasi.offPending":
    "Spegnendo il cancello, l'approvazione in corso viene annullata: chi doveva decidere non la trova più tra le cose da approvare.",
  "projects.fasi.close": "Chiudi",
  "projects.fasi.position": "{n} di {total}",
  "projects.fasi.gate.none": "Si passa alla fase successiva senza approvazione.",
  "projects.fasi.gate.open": "Per passare alla fase successiva serve un'approvazione, non ancora chiesta.",
  "projects.fasi.gate.pending": "In approvazione.",
  "projects.fasi.gate.pendingBy": "In approvazione: decide {names}.",
  "projects.fasi.gate.approved": "Approvato.",
  "projects.fasi.gate.approvedBy": "Approvato da {name} il {date}.",
  "projects.fasi.gate.rejected": "Respinto.",
  "projects.fasi.gate.rejectedBy": "Respinto da {name} il {date}.",
  "projects.fasi.gate.comment": "Motivazione: «{text}»",
  "projects.fasi.gate.sponsor": "Di norma decide lo sponsor del progetto: {names}.",
  "projects.fasi.gate.noSponsor":
    "Di norma decide lo sponsor del progetto, che non è ancora indicato: aggiungilo tra le persone del progetto.",
  "projects.fasi.gate.missingDocs": {
    one: "Prima di chiedere l'approvazione va completato questo documento:",
    other: "Prima di chiedere l'approvazione vanno completati questi {count} documenti:",
  },
  "projects.fasi.gate.ask": "Chiedi l'approvazione del cancello",
  "projects.fasi.gate.askAgain": "Chiedi di nuovo l'approvazione",
  "projects.fasi.gate.label": "Cancello",
  "projects.fasi.editHint":
    "Qui si modifica il piano: nome, posizione, cancello. Per andare avanti si chiede l'approvazione del cancello dalla fase.",
  "projects.fasi.current": "corrente",
  "projects.fasi.gate.after": "Si chiede dopo l'approvazione di «{name}».",
  "projects.fasi.gate.since": { one: "In attesa da {count} giorno", other: "In attesa da {count} giorni" },
  "projects.fasi.gate.sinceToday": "In attesa da oggi",
  "projects.fasi.gate.meeting": "{body}: seduta del {date}",
  "projects.fasi.gate.noMeeting": "{body}: nessuna seduta prenotata",
  "projects.fasi.gate.openMeeting": "Decide {body}: prossima seduta il {date}.",
  "projects.fasi.gate.openNoMeeting": "Decide {body}: nessuna seduta prevista, va prenotata.",
  "projects.fasi.gate.members": "Ne fanno parte: {names}.",
  "projects.fasi.offModel.title": "Spegni il cancello previsto dal modello",
  "projects.fasi.offModel.help":
    "Il modello del piano prevede questo cancello. Si può spegnere, ma serve scrivere perché: la motivazione resta nel registro.",
  "projects.fasi.offModel.helpPending":
    "Il modello del piano prevede questo cancello. Si può spegnere, ma serve scrivere perché, e l'approvazione in corso viene annullata: la motivazione resta nel registro.",
  "projects.fasi.offModel.why": "Perché lo spegni",
  "projects.fasi.offModel.go": "Spegni il cancello",
} satisfies Source;

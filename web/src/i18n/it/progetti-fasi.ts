// Progetti, fasi del piano e cancelli di approvazione: menu per fase, «+ Fase», richiesta del cancello.
import type { Source } from "../types";

export default {
  "progetti.governance.review": "Verifica indipendente",
  "progetti.governance.reviewRule":
    "Basta una firma. Sono esclusi il richiedente, gli esecutori della fase e chi ha già firmato. Dai passi successivi al primo è escluso anche il gruppo che attesta il lavoro.",
  "progetti.governance.reviewAdded": "{rule} · Passo {n} con verifica indipendente.",
  "progetti.governance.reviewRemoved": "{rule} · Verifica indipendente rimossa dal passo {n}.",
  "progetti.governance.omitted": "Esclusi per partecipazione al lavoro · {n}",
  "progetti.governance.oneLeft": "Una sola persona disponibile",

  "progetti.governance.phase": "Fase del piano",
  "progetti.governance.authorized": "Change di produzione già autorizzato",
  "progetti.governance.approvedChange":
    "Il change associato al rilascio in produzione è già autorizzato. Resta la verifica di questa fase.",
  "progetti.governance.policyHint":
    "La prima regola applicabile decide chi firma. Metti i casi specifici prima di quelli generali. Una fase rinominata mantiene il nome originale per la scelta della regola.",
  "progetti.governance.addPhase": "Aggiungi una regola per fase",
  "progetti.governance.newPhase": "Scegli una fase",
  "progetti.governance.up": "Sposta prima la regola {n}",
  "progetti.governance.down": "Sposta dopo la regola {n}",
  "progetti.governance.original": "Regola della fase originale «{name}»",
  "progetti.governance.details": "Vedi chi firma per {name}",
  "progetti.governance.evidence":
    "Per il Deployment il change risulta autorizzato solo con un’unica richiesta collegata, un solo change autorizzato senza condizioni aperte e un unico rilascio in produzione pianificato e valido.",
  "progetti.governance.groupOne": "Basta una firma del gruppo",
  "progetti.governance.stage": "Passo {n} di {total}",

  "progetti.governance.or": "oppure",

  "progetti.governance.eligible": "Può firmare",
  "progetti.governance.uncovered":
    "Nessuna firma personale disponibile. Verifica la seduta dell’organo o contatta chi gestisce l’iter.",

  "progetti.governance.changeManager": "Change manager",

  "progetti.mandati.title": "Copertura e responsabilità",
  "progetti.mandati.description":
    "L’amministratore dell’organizzazione mantiene tutti i poteri. Il riesame è successivo e riguarda solo questa organizzazione.",
  "progetti.mandati.teams": "Gruppi senza persone attive",
  "progetti.mandati.bodies": "Organi senza margine sul quorum",
  "progetti.mandati.signers": "Firme nominali senza supplenza",
  "progetti.mandati.reviews": "Interventi da riesaminare",
  "progetti.mandati.open": "Apri controlli",
  "progetti.mandati.close": "Nascondi controlli",
  "progetti.mandati.rules": "Regole dell’organizzazione",
  "progetti.mandati.guidance":
    "Risolvi le carenze di copertura prima di attivare i vincoli. Le regole si applicano alle nuove operazioni. Verifica gli incarichi delle persone in Persone e accessi.",
  "progetti.mandati.mandates":
    "Richiedi permessi espliciti per pianificazione globale, configurazione DevSecOps e amministrazione requisiti",
  "progetti.mandati.coverage":
    "Verifica firme indipendenti e quorum all’invio. Controlla i destinatari fissi alla pubblicazione dell’iter",
  "progetti.mandati.independent_reviews": "Separa chi compila da chi decide la valutazione",
  "progetti.mandati.controlled_docs": "Richiedi autore, revisore e firmatario distinti per i documenti controllati",
  "progetti.mandati.independent_bia": "Separa preparazione e firma della BIA per versione",
  "progetti.mandati.benefits": "Invia le nuove misure dei benefici alla firma dello sponsor in Approvazioni",
  "progetti.mandati.config_reason":
    "Chiedi il motivo della pubblicazione amministrativa diretta di modifiche sensibili",
  "progetti.mandati.save": "Salva regole",
  "progetti.mandati.review": "Registra riesame",
  "progetti.mandati.note": "Motivazione o esito del riesame",
  "progetti.mandati.mine": "Serve un altro amministratore per il riesame.",
  "progetti.mandati.done": "Operazione registrata",
  "progetti.mandati.teamHelp":
    "Verifica gli incarichi collegati. Chiedi al responsabile dell’area di indicare un titolare o una sostituzione valida.",
  "progetti.mandati.bodyHelp":
    "Si contano i votanti attivi, inclusi i gruppi. Il margine simula un’assenza. Le presenze effettive si verificano in seduta.",
  "progetti.mandati.namedHelp":
    "Supplenze in corso, escluse le persone già nominate dal medesimo iter. Le deleghe si gestiscono dalla scheda della persona.",
  "progetti.mandati.none": "Nessuna voce da verificare",
  "progetti.mandati.other": "Almeno un votante in comune con",
  "progetti.mandati.active": "Persone attive",
  "progetti.mandati.voters": "Votanti",
  "progetti.mandati.uses": "Incarichi collegati",
  "progetti.mandati.oversight": "Responsabilità di configurazione con meno di due titolari attivi",
  "progetti.mandati.tom": "Programma, stream e progetto",
  "progetti.mandati.install": "Prepara gli incarichi TOM",
  "progetti.mandati.prepared": "Incarichi TOM disponibili",
  "progetti.mandati.matrix":
    "Il catalogo distingue Compliance per le domande e per i controlli, referente rischi e organo deliberante. La preparazione conserva i nomi personalizzati. Le persone vanno nominate separatamente.",
  "progetti.mandati.program": "Programma · OPS HUB coordina. Il referente OPS segue il programma.",
  "progetti.mandati.stream": "Stream · il PM OPS coordina il lavoro dello stream. Il PM governa il piano di progetto.",
  "progetti.mandati.service":
    "Applicazione · il referente IT segue gli aspetti tecnici. Il titolare del dato misura il beneficio. Il responsabile in esercizio accetta il passaggio.",
  "progetti.mandati.implicit": "Questo ruolo concede anche",
  "progetti.mandati.separate": "Da assegnare separatamente",
  "progetti.mandati.plan": "Pianificazione di tutti i progetti",
  "progetti.mandati.dev": "Configurazione DevSecOps",
  "progetti.mandati.req": "Amministrazione requisiti",
  "progetti.mandati.biaCombined":
    "Il ruolo comprende sia la scrittura sia la firma delle BIA. Verifica la regola di indipendenza.",

  "progetti.governance.threshold":
    "Applicazione immediata fino a {amount} {cur} inclusi. Nessun passo di firma per questo importo.",
  "progetti.governance.noSign": "La regola applicabile non richiede firme.",
  "progetti.governance.conflict":
    "Hai partecipato alla compilazione. Per la decisione serve un altro valutatore abilitato. In assenza di alternative contatta il responsabile del team.",
  "progetti.governance.bia": "Hai preparato questa versione. Per l’approvazione serve una firma indipendente.",
  "progetti.governance.docs":
    "La stessa persona compare tra revisori e firmatari. Separa gli incarichi per questa versione e scegli persone diverse dall’autore.",
  "progetti.governance.author":
    "Indica chi conosce la fonte del dato. La decisione spetta a una persona diversa da chi registra il risultato.",
  "progetti.governance.approval": "Apri le approvazioni per la verifica del beneficio",
  "progetti.governance.measured": "Hai registrato la misura. La decisione spetta a un altro firmatario.",
  "progetti.governance.window": "Responsabilità nella finestra di rilascio",
  "progetti.governance.count": "{n} su 4 coperti",
  "progetti.governance.backup": "Supplente",
  "progetti.governance.reserve": "Con supplente attivo",
  "progetti.governance.noBackup": "Senza supplente attivo",
  "progetti.governance.unset": "Da nominare",
  "progetti.governance.owner": "Gestore versione",
  "progetti.governance.executor": "Esecutore",
  "progetti.governance.acceptance": "Accettazione in esercizio",
  "progetti.governance.authorizer": "Autorizzazione",
  "progetti.governance.source": "Dal change",
  "progetti.governance.oper": "Esercizio",
  "progetti.governance.record": "Salva incarico",
  "progetti.governance.advice":
    "Gli incarichi organizzano il lavoro nella finestra. Per firmare servono l’iter previsto o una delega valida.",
  "progetti.governance.distinct": "Verifica il cumulo di incarichi prima della finestra.",
  "progetti.governance.manifest":
    "La distinta esclude la voce. Chiedi la rettifica alla pipeline o una verifica d’ufficio motivata.",

  "progetti.governance.locked": "Fase protetta",
  "progetti.governance.help":
    "Il piano è consolidato. Gestisci le attività e chiedi le firme. Per cambiare la struttura, proponi una variazione del piano.",
  "progetti.governance.noMandate": "La struttura del piano è riservata a chi ha un incarico di pianificazione.",
  "progetti.governance.missing": "Nessun iter applicabile. Segnalalo a chi configura le approvazioni.",
  "progetti.governance.blocked":
    "Firme indipendenti o quorum insufficienti. Chiedi al responsabile dell’iter o a chi amministra l’organizzazione di verificare le supplenze.",
  "progetti.governance.body": "Organo",
  "progetti.governance.role": "Incarico",
  "progetti.governance.member": "Persona",
  "progetti.governance.group": "Gruppo",
  "progetti.governance.quorum": "Quorum {n}",
  "progetti.governance.sub": "Supplenti",
  "progetti.governance.excluded": "Richiedente escluso",
  "progetti.governance.exception": "Richiedi deroga",
  "progetti.governance.explain":
    "Motivo e impatto. La deroga vale per questo passaggio. Fino alla decisione restano validi il cancello e i requisiti documentali.",
  "progetti.governance.submit": "Invia al medesimo iter di firma",
  "progetti.governance.waiver": "Deroga",
  "progetti.governance.either": "Una firma",
  "progetti.governance.all": "Tutti i titolari",

  "progetti.fasi.title": "Fasi e cancelli",
  "progetti.fasi.help":
    "Le fasi raggruppano il piano. Un cancello chiede un'approvazione prima di passare alla fase successiva.",
  "progetti.fasi.none": "Il progetto non ha fasi: aggiungine una per raggruppare il piano.",
  "progetti.fasi.add": "+ Fase",
  "progetti.fasi.addTitle": "Nuova fase",
  "progetti.fasi.name": "Nome della fase",
  "progetti.fasi.addGo": "Aggiungi la fase",
  "progetti.fasi.gateToggle": "Serve un'approvazione per passare alla fase successiva",
  "progetti.fasi.menu": "Modifica",
  "progetti.fasi.menuAria": "Modifica la fase {name}",
  "progetti.fasi.menuTitle": "Fase «{name}»",
  "progetti.fasi.rename": "Salva il nome",
  "progetti.fasi.moveUp": "Sposta prima",
  "progetti.fasi.moveDown": "Sposta dopo",
  "progetti.fasi.delete": "Elimina la fase",
  "progetti.fasi.deleteConfirm": "Sì, elimina",
  "progetti.fasi.deleteHint": "Le voci della fase restano nel piano, senza fase.",
  "progetti.fasi.deleteHintPending":
    "Le voci della fase restano nel piano, senza fase. L'approvazione del cancello in corso viene annullata.",
  "progetti.fasi.offPending":
    "Spegnendo il cancello, l'approvazione in corso viene annullata: chi doveva decidere non la trova più tra le cose da approvare.",
  "progetti.fasi.close": "Chiudi",
  "progetti.fasi.position": "{n} di {total}",
  "progetti.fasi.gate.none": "Si passa alla fase successiva senza approvazione.",
  "progetti.fasi.gate.open": "Per passare alla fase successiva serve un'approvazione, non ancora chiesta.",
  "progetti.fasi.gate.pending": "In approvazione.",
  "progetti.fasi.gate.pendingBy": "In approvazione: decide {names}.",
  "progetti.fasi.gate.approved": "Approvato.",
  "progetti.fasi.gate.approvedBy": "Approvato da {name} il {date}.",
  "progetti.fasi.gate.rejected": "Respinto.",
  "progetti.fasi.gate.rejectedBy": "Respinto da {name} il {date}.",
  "progetti.fasi.gate.comment": "Motivazione: «{text}»",
  "progetti.fasi.gate.sponsor": "Di norma decide lo sponsor del progetto: {names}.",
  "progetti.fasi.gate.noSponsor":
    "Di norma decide lo sponsor del progetto, che non è ancora indicato: aggiungilo tra le persone del progetto.",
  "progetti.fasi.gate.missingDocs": {
    one: "Prima di chiedere l'approvazione va completato questo documento:",
    other: "Prima di chiedere l'approvazione vanno completati questi {count} documenti:",
  },
  "progetti.fasi.gate.ask": "Chiedi l'approvazione del cancello",
  "progetti.fasi.gate.askAgain": "Chiedi di nuovo l'approvazione",
  "progetti.fasi.gate.label": "Cancello",
  "progetti.fasi.editHint":
    "Qui si modifica il piano: nome, posizione, cancello. Per andare avanti si chiede l'approvazione del cancello dalla fase.",
  "progetti.fasi.current": "corrente",
  "progetti.fasi.gate.after": "Si chiede dopo l'approvazione di «{name}».",
  "progetti.fasi.gate.since": { one: "In attesa da {count} giorno", other: "In attesa da {count} giorni" },
  "progetti.fasi.gate.sinceToday": "In attesa da oggi",
  "progetti.fasi.gate.meeting": "{body}: seduta del {date}",
  "progetti.fasi.gate.noMeeting": "{body}: nessuna seduta prenotata",
  "progetti.fasi.gate.openMeeting": "Decide {body}: prossima seduta il {date}.",
  "progetti.fasi.gate.openNoMeeting": "Decide {body}: nessuna seduta prevista, va prenotata.",
  "progetti.fasi.gate.members": "Ne fanno parte: {names}.",
  "progetti.fasi.offModel.title": "Spegni il cancello previsto dal modello",
  "progetti.fasi.offModel.help":
    "Il modello del piano prevede questo cancello. Si può spegnere, ma serve scrivere perché: la motivazione resta nel registro.",
  "progetti.fasi.offModel.helpPending":
    "Il modello del piano prevede questo cancello. Si può spegnere, ma serve scrivere perché, e l'approvazione in corso viene annullata: la motivazione resta nel registro.",
  "progetti.fasi.offModel.why": "Perché lo spegni",
  "progetti.fasi.offModel.go": "Spegni il cancello",
} satisfies Source;

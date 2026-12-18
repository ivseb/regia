// Primo avvio guidato: «Inizia da qui», modelli per tipo di azienda e cosa è applicato (area «configurazione»).
// Le chiavi iniziano con «settings.»: vedi docs/development/texts-and-languages.md.
import type { Source } from "../types";

export default {
  "settings.avvio.gapsAction": "Assegna i compiti scoperti",
  "settings.avvio.gapsTitle": "Persone invitate, compiti da assegnare",
  "settings.avvio.path": "configurazione / inizia da qui",
  "settings.avvio.title": "Inizia da qui",
  "settings.avvio.nav": "Inizia da qui",
  "settings.avvio.tab.steps": "Passi",
  "settings.avvio.tab.models": "Modelli",
  "settings.avvio.tab.applied": "Cosa è applicato",

  "settings.avvio.intro":
    "I passi per mettere in piedi l'organizzazione. Lo stato di ogni passo lo calcola il sistema da ciò che c'è davvero: non devi spuntare niente.",
  "settings.avvio.progress": "{done} di {total} passi fatti",
  "settings.avvio.stato.fatto": "fatto",
  "settings.avvio.stato.dafare": "da fare",
  "settings.avvio.stato.creato": "Creato",
  "settings.avvio.stato.nuovo": "Nuovo",
  "settings.avvio.stato.presente": "Già presente",
  "settings.avvio.nonServe": "Non serve: il modulo è spento.",
  "settings.avvio.open": "Apri: {name}",
  "settings.avvio.review": "Rivedi",
  "settings.avvio.vai": "Vai",
  "settings.avvio.seeModels": "Parti da un modello",
  "settings.avvio.reclose": "Richiudi «Inizia da qui»",
  "settings.avvio.reclosed": "«Inizia da qui» è richiusa.",
  "settings.avvio.riapri": "Riapri",
  "settings.avvio.recloseAfter": "Potrai richiuderla quando tutti i passi sono fatti.",
  "settings.avvio.striscia.testo": "Inizia da qui: {done} di {total} passi fatti.",
  "settings.avvio.striscia.open": "Apri",

  "settings.setup.step.organization.title": "Organizzazione e lingua",
  "settings.setup.step.organization.text":
    "Scegli la lingua dell'organizzazione: i nomi di tipi, fasi e processi nascono in quella lingua.",
  "settings.setup.step.organization.done": "La lingua dell'organizzazione è scelta.",
  "settings.setup.step.organization.todo": "Non l'hai ancora scelta: per ora è l'italiano.",
  "settings.setup.step.modules.title": "Moduli scelti",
  "settings.setup.step.modules.text":
    "Tieni accese solo le parti del prodotto che usate: le altre spariscono da menu e ricerche.",
  "settings.setup.step.modules.done": "I moduli sono stati scelti.",
  "settings.setup.step.modules.todo": "Per ora sono accesi tutti i moduli.",
  "settings.setup.step.people.title": "Persone invitate",
  "settings.setup.step.people.text": "Invita colleghe e colleghi e dai a ciascuno il ruolo giusto.",
  "settings.setup.step.people.done": {
    one: "{count} persona oltre a te.",
    other: "{count} persone oltre a te.",
  },
  "settings.setup.step.people.gaps": {
    one: "{count} persona oltre a te, ma {gaps} azioni non hanno ancora nessuno che le faccia: dai il ruolo in «Chi fa cosa».",
    other:
      "{count} persone oltre a te, ma {gaps} azioni non hanno ancora nessuno che le faccia: dai il ruolo in «Chi fa cosa».",
  },
  "settings.setup.step.people.todo": "Per ora ci sei solo tu.",
  "settings.setup.step.team.title": "Team",
  "settings.setup.step.team.text": "Crea i team che fanno il lavoro: ognuno ha la sua board.",
  "settings.setup.step.team.done": { one: "{count} team.", other: "{count} team." },
  "settings.setup.step.team.todo": "Nessun team: la board non ha dove mostrare il lavoro.",
  "settings.setup.step.process.title": "Processo della richiesta",
  "settings.setup.step.process.text":
    "Guarda le fasi con cui una richiesta arriva alla decisione e adattale al vostro modo di lavorare.",
  "settings.setup.step.process.done": "Il processo è stato adattato o confermato.",
  "settings.setup.step.process.todo":
    "Stai usando il processo di partenza: controllalo, adattalo o parti da un modello.",
  "settings.setup.step.bodies.title": "Organi di governo",
  "settings.setup.step.bodies.text": "I comitati che decidono: chi ne fa parte e di cosa rispondono.",
  "settings.setup.step.bodies.done": { one: "{count} organo di governo.", other: "{count} organi di governo." },
  "settings.setup.step.bodies.todo": "C'è solo il comitato investimenti, con te dentro.",
  "settings.setup.step.regulations.title": "Norme applicabili",
  "settings.setup.step.regulations.text":
    "Carica i cataloghi normativi che vi riguardano e decidi a quali requisiti siete soggetti.",
  "settings.setup.step.regulations.done": { one: "{count} norma caricata.", other: "{count} norme caricate." },
  "settings.setup.step.regulations.todo": "Nessuna norma caricata.",
  "settings.setup.step.code.title": "Codice e vulnerabilità",
  "settings.setup.step.code.text":
    "Collega GitHub, Gitea o GitLab: Regia legge rilasci e scansioni, e «Prepara le vulnerabilità» ti dice applicazione per applicazione cosa manca.",
  "settings.setup.step.code.done": {
    one: "{count} integrazione con il codice.",
    other: "{count} integrazioni con il codice.",
  },
  "settings.setup.step.code.todo": "Nessun repository collegato ancora.",
  "settings.setup.step.request.title": "Prima richiesta",
  "settings.setup.step.request.text": "Inserisci una richiesta vera per provare il percorso dall'invio alla decisione.",
  "settings.setup.step.request.done": {
    one: "{count} richiesta inserita.",
    other: "{count} richieste inserite.",
  },
  "settings.setup.step.request.todo": "Nessuna richiesta ancora.",

  "settings.avvio.modelli.intro":
    "Un modello porta in un colpo solo ciò che serve a un tipo di azienda: moduli, processi, organi di governo e norme. Prima di applicarlo vedi esattamente cosa crea; non cancella e non sovrascrive niente di ciò che c'è già.",
  "settings.avvio.modello.banca_assicurazione.nome": "Banca o assicurazione",
  "settings.avvio.modello.banca_assicurazione.testo":
    "DORA, NIS2, comitati e rischi IT. Usa insieme conformità, DevSecOps e architettura.",
  "settings.avvio.modello.software_house.nome": "Software house",
  "settings.avvio.modello.software_house.testo":
    "Prodotto, rilasci e sicurezza della pipeline. Disponibile prossimamente.",
  "settings.avvio.modello.pmi.nome": "PMI",
  "settings.avvio.modello.pmi.testo":
    "Poche persone e pochi processi: il minimo per partire. Disponibile prossimamente.",
  "settings.avvio.modello.pa.nome": "Pubblica amministrazione",
  "settings.avvio.modello.pa.testo": "Norme AgID, procedimenti e trasparenza. Disponibile prossimamente.",
  "settings.avvio.modello.consulente.nome": "Consulente o studio",
  "settings.avvio.modello.consulente.testo": "Più clienti, ognuno con il suo spazio. Disponibile prossimamente.",
  "settings.avvio.incoming": "In arrivo",
  "settings.avvio.applicato": "Applicato",
  "settings.avvio.anteprima": "Vedi cosa crea",
  "settings.avvio.closePreview": "Chiudi l'anteprima",
  "settings.avvio.applica": "Applica il modello",
  "settings.avvio.applicazione": "Applico…",
  "settings.avvio.deletesNothing": "Non cancella né sovrascrive ciò che c'è già.",
  "settings.avvio.backToSteps": "Torna ai passi",
  "settings.avvio.seeApplied": "Vedi cosa è applicato",
  "settings.avvio.willCreate": "Applicandolo si creano {new} oggetti; {present} ci sono già e restano come sono.",
  "settings.avvio.fatto": "Fatto: creati {new} oggetti, {present} c'erano già.",
  "settings.avvio.toVerify": "Da verificare",
  "settings.avvio.useBody": "Usa «{name}», che c'è già dello stesso tipo: non ne crea un secondo.",
  "settings.avvio.regulationNote":
    "I testi normativi dei cataloghi di partenza sono sintesi scritte da Regia e nessuna persona li ha ancora verificati: non fanno fede. Confrontali con la fonte ufficiale, poi segnali come verificati.",
  "settings.avvio.voci": { one: "{count} voce", other: "{count} voci" },
  "settings.avvio.kind.module": "Moduli accesi",
  "settings.avvio.kind.type": "Tipi di elemento",
  "settings.avvio.kind.process": "Processi",
  "settings.avvio.kind.body": "Organi di governo",
  "settings.avvio.kind.catalog": "Cataloghi normativi",
  // Modello «Demand snello, valutazioni nel progetto» (docs/development/project-assessments.md).
  "settings.avvio.kind.review_type": "Tipi di valutazione",
  "settings.avvio.kind.version": "Nuove versioni dei processi",
  "settings.avvio.modello.demand_snello.nome": "Demand snello, valutazioni nel progetto",
  "settings.avvio.modello.demand_snello.testo":
    "La richiesta decide cosa fare e il budget con una stima di massima; sicurezza, architettura, privacy e compliance si valutano sul progetto e su ogni applicazione toccata. Pubblica nuove versioni dei processi: le richieste già avviate restano sul loro percorso.",
  "settings.avvio.kind.setting": "Impostazioni",
  "settings.avvio.kind.plan_template": "Modelli di piano",
  "settings.avvio.kind.document_plan": "Piano documentale",
  "settings.avvio.kind.space": "Spazi dei documenti",
  "settings.avvio.kind.approval_policy": "Chi approva",
  "settings.avvio.kind.gate_rule": "Gate di rilascio",
  "settings.avvio.kind.waiver_class": "Classi di deroga",
  "settings.avvio.kind.change_model": "Modelli di change standard",
  "settings.avvio.kind.agenda": "Finestre dell'agenda",
  "settings.avvio.modello.sdlc_regolato.nome": "SDLC regolato",
  "settings.avvio.modello.sdlc_regolato.testo":
    "Demand annuale, valutazioni sul progetto, piano documentale per dimensione, change e CAB solo quando servono, sicurezza per classe. Contenuti d'esempio: i vostri questionari e il vostro catalogo si importano.",

  "settings.avvio.applicato.intro":
    "Tutto ciò che è arrivato da un modello o dal pacchetto di partenza, e in che stato è adesso. Un processo modificato si può riportare all'originale: vedi prima cosa cambia.",
  "settings.avvio.applicato.modelli": "Modelli applicati",
  "settings.avvio.applicato.noModel": "Nessun modello applicato.",
  "settings.avvio.applicato.il": "applicato il {date} da {by}",
  "settings.avvio.applicato.processes": "Processi di partenza",
  "settings.avvio.applicato.catalogs_it": "Cataloghi normativi",
  "settings.avvio.applicato.noCatalogFound": "Nessun catalogo di partenza caricato.",
  "settings.avvio.applicato.organi": "Organi di governo portati dai modelli",
  "settings.avvio.applicato.noBody": "Nessuno.",
  "settings.avvio.versione": "versione {n}",
  "settings.avvio.processo.original": "Come in partenza",
  "settings.avvio.processo.modified": "Modificato",
  "settings.avvio.processo.unknown": "Non confrontabile",
  "settings.avvio.restoredOn": "ripristinato il {date}",
  "settings.avvio.restorePackage": "Ripristina il pacchetto di partenza: {name}",
  "settings.avvio.ripristina": "Ripristina l'originale",
  "settings.avvio.markVerified": "Segna come verificato: {name}",
  "settings.avvio.markVerifiedShort": "Segna come verificato",
  "settings.avvio.verifiedOn": "Verificato il {date} da {by}",
  "settings.avvio.manageModules": "Gestisci i moduli",

  "settings.avvio.whatChanges": "Cosa cambia",
  "settings.avvio.restorationExplain":
    "«{name}» torna alla versione di partenza e si pubblica come nuova versione (ora è la {version}). La storia resta: potrai sempre tornare indietro.",
  "settings.avvio.noDifference": "Nessuna differenza trovata.",
  "settings.avvio.ora": "Ora",
  "settings.avvio.dopo": "Dopo",
  "settings.avvio.draftReplaced": "C'è una bozza non pubblicata: verrà sostituita.",
  "settings.avvio.elementsRemain": {
    one: "{count} elemento già avviato resta sulla sua versione; lo sposti dalla pagina Processi.",
    other: "{count} elementi già avviati restano sulla loro versione; li sposti dalla pagina Processi.",
  },
  "settings.avvio.versionChanged": "Nel frattempo qualcuno ha pubblicato una nuova versione: riapri l'anteprima.",
  "settings.avvio.ripristino": "Ripristino…",
  "settings.avvio.confirmRestore": "Conferma il ripristino",
  "settings.avvio.offPath": "fuori percorso",
  "settings.avvio.fase": "Fase",
  "settings.avvio.passaggio": "Passaggio",
  "settings.avvio.gate": "Controlli",
  "settings.avvio.regola": "Regola",
  "settings.avvio.stato.starting": "di partenza, da rivedere",
  "settings.setup.step.starter":
    "Di partenza, da rivedere: c'è già del contenuto, portato da un modello o nato con l'organizzazione, e nessuno l'ha ancora riguardato.",
  "settings.setup.step.bodies.starter": {
    one: "Di partenza, da rivedere: {count} organo, ma dentro non c'è nessuno a parte te.",
    other: "Di partenza, da rivedere: {count} organi, ma dentro non c'è nessuno a parte te.",
  },
  "settings.avvio.fineAsIs": "Va bene così",
  "settings.avvio.fineAsIsFor": "Va bene così: {name}",
  "settings.avvio.zero.title": "Parti da un modello o da vuoto",
  "settings.avvio.zero.text":
    "Un modello porta in un colpo solo moduli, processi, organi e norme per un tipo di azienda, e poi lo adatti. Se preferisci, parti da vuoto e fai i passi qui sotto uno alla volta.",
  "settings.avvio.zero.fatto": "Hai applicato «{name}»: i passi qui sotto sono quelli da completare.",
  "settings.avvio.zero.choose": "Scegli un modello",
  "settings.avvio.ora.title": "Ora fai questo",
  "settings.avvio.ora.intro":
    "In quest'ordine: prima le persone nei ruoli e nei team, poi spazi, processi e valutazioni.",
  "settings.avvio.groupCount": "{new} nuovi · {present} già presenti",
  "settings.avvio.riga.cambia": "Nel lavoro",
  "settings.avvio.riga.somma": "Con altri modelli",
  "settings.avvio.riga.indietro": "Tornare indietro",
  "settings.avvio.indietro":
    "Non c'è un pulsante «Annulla»: il modello non cancella né sovrascrive niente, ma ciò che crea resta. Gli oggetti nuovi si archiviano o si modificano a mano; un processo modificato si riporta all'originale da «Cosa è applicato».",
  "settings.avvio.modello.banca_assicurazione.cambia":
    "Accende conformità, DevSecOps e architettura, carica DORA e NIS2 (testi da verificare) e crea quattro comitati: rischi ICT, sicurezza delle informazioni, architetture e modifiche (CAB).",
  "settings.avvio.modello.banca_assicurazione.somma":
    "Si somma agli altri: ciò che c'è già resta com'è. È il modello delle norme e dei comitati del settore; il processo di sviluppo lo porta «SDLC regolato». Il comitato modifiche (CAB) in comune non si duplica.",
  "settings.avvio.modello.demand_snello.cambia":
    "Sposta le valutazioni di sicurezza, architettura, privacy e compliance dalla richiesta al progetto, con nuove versioni dei processi: le richieste già avviate restano sul loro percorso.",
  "settings.avvio.modello.demand_snello.somma":
    "È la base di «SDLC regolato», che lo include: non servono tutti e due.",
  "settings.avvio.modello.sdlc_regolato.cambia":
    "Porta il processo regolato completo: campi, requisiti, questionari, piano documentale per dimensione, gate di rilascio, deroghe, change e CAB, con contenuti d'esempio da sostituire con i vostri.",
  "settings.avvio.modello.sdlc_regolato.somma":
    "Include «Demand snello». «Banca o assicurazione» non lo sostituisce: aggiunge le norme e i comitati del settore, e i due si possono applicare uno dopo l'altro.",
  "settings.avvio.modello.persona_sola.cambia":
    "Crea un team, una board kanban e un flusso Da fare, In corso, Fatto; spegne domanda e conformità.",
  "settings.avvio.modello.persona_sola.somma":
    "È per chi lavora da solo: spegne moduli che gli altri modelli accendono, non si somma a loro.",
  "settings.avvio.conferma.titolo": "Applico «{name}»?",
  "settings.avvio.conferma.testo":
    "Si creano {new} oggetti nuovi; {present} ci sono già e restano come sono. Non si annulla con un pulsante: vuoi procedere?",
  "settings.avvio.conferma.si": "Sì, applica il modello",
  "settings.avvio.applicato.theSystem": "applicato il {date} dalla riga di comando",
  "settings.avvio.carriedBy": "portato dal modello «{name}»",
} satisfies Source;

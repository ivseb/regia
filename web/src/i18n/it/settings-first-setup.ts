// Primo avvio guidato: «Inizia da qui», modelli per tipo di azienda e cosa è applicato (area «configurazione»).
// Le chiavi iniziano con «settings.»: vedi docs/sviluppo/testi-e-lingue.md.
import type { Source } from "../types";

export default {
  "settings.avvio.gapsAction": "Assegna i compiti scoperti",
  "settings.avvio.gapsTitle": "Persone invitate, compiti da assegnare",
  "settings.avvio.path": "configurazione / inizia da qui",
  "settings.avvio.title": "Inizia da qui",
  "settings.avvio.nav": "Inizia da qui",
  "settings.avvio.tab.passi": "Passi",
  "settings.avvio.tab.modelli": "Modelli",
  "settings.avvio.tab.applicato": "Cosa è applicato",

  "settings.avvio.intro":
    "I passi per mettere in piedi l'organizzazione. Lo stato di ogni passo lo calcola il sistema da ciò che c'è davvero: non devi spuntare niente.",
  "settings.avvio.progress": "{done} di {total} passi fatti",
  "settings.avvio.stato.fatto": "fatto",
  "settings.avvio.stato.dafare": "da fare",
  "settings.avvio.stato.creato": "Creato",
  "settings.avvio.stato.nuovo": "Nuovo",
  "settings.avvio.stato.presente": "Già presente",
  "settings.avvio.nonServe": "Non serve: il modulo è spento.",
  "settings.avvio.apri": "Apri: {name}",
  "settings.avvio.rivedi": "Rivedi",
  "settings.avvio.vai": "Vai",
  "settings.avvio.vediModelli": "Parti da un modello",
  "settings.avvio.richiudi": "Richiudi «Inizia da qui»",
  "settings.avvio.richiusa": "«Inizia da qui» è richiusa.",
  "settings.avvio.riapri": "Riapri",
  "settings.avvio.richiudiDopo": "Potrai richiuderla quando tutti i passi sono fatti.",
  "settings.avvio.striscia.testo": "Inizia da qui: {done} di {total} passi fatti.",
  "settings.avvio.striscia.apri": "Apri",

  "settings.avvio.step.organizzazione.title": "Organizzazione e lingua",
  "settings.avvio.step.organizzazione.text":
    "Scegli la lingua dell'organizzazione: i nomi di tipi, fasi e processi nascono in quella lingua.",
  "settings.avvio.step.organizzazione.done": "La lingua dell'organizzazione è scelta.",
  "settings.avvio.step.organizzazione.todo": "Non l'hai ancora scelta: per ora è l'italiano.",
  "settings.avvio.step.moduli.title": "Moduli scelti",
  "settings.avvio.step.moduli.text":
    "Tieni accese solo le parti del prodotto che usate: le altre spariscono da menu e ricerche.",
  "settings.avvio.step.moduli.done": "I moduli sono stati scelti.",
  "settings.avvio.step.moduli.todo": "Per ora sono accesi tutti i moduli.",
  "settings.avvio.step.persone.title": "Persone invitate",
  "settings.avvio.step.persone.text": "Invita colleghe e colleghi e dai a ciascuno il ruolo giusto.",
  "settings.avvio.step.persone.done": {
    one: "{count} persona oltre a te.",
    other: "{count} persone oltre a te.",
  },
  "settings.avvio.step.persone.gaps": {
    one: "{count} persona oltre a te, ma {gaps} azioni non hanno ancora nessuno che le faccia: dai il ruolo in «Chi fa cosa».",
    other:
      "{count} persone oltre a te, ma {gaps} azioni non hanno ancora nessuno che le faccia: dai il ruolo in «Chi fa cosa».",
  },
  "settings.avvio.step.persone.todo": "Per ora ci sei solo tu.",
  "settings.avvio.step.team.title": "Team",
  "settings.avvio.step.team.text": "Crea i team che fanno il lavoro: ognuno ha la sua board.",
  "settings.avvio.step.team.done": { one: "{count} team.", other: "{count} team." },
  "settings.avvio.step.team.todo": "Nessun team: la board non ha dove mostrare il lavoro.",
  "settings.avvio.step.processo.title": "Processo della richiesta",
  "settings.avvio.step.processo.text":
    "Guarda le fasi con cui una richiesta arriva alla decisione e adattale al vostro modo di lavorare.",
  "settings.avvio.step.processo.done": "Il processo è stato adattato o confermato.",
  "settings.avvio.step.processo.todo":
    "Stai usando il processo di partenza: controllalo, adattalo o parti da un modello.",
  "settings.avvio.step.organi.title": "Organi di governo",
  "settings.avvio.step.organi.text": "I comitati che decidono: chi ne fa parte e di cosa rispondono.",
  "settings.avvio.step.organi.done": { one: "{count} organo di governo.", other: "{count} organi di governo." },
  "settings.avvio.step.organi.todo": "C'è solo il comitato investimenti, con te dentro.",
  "settings.avvio.step.norme.title": "Norme applicabili",
  "settings.avvio.step.norme.text":
    "Carica i cataloghi normativi che vi riguardano e decidi a quali requisiti siete soggetti.",
  "settings.avvio.step.norme.done": { one: "{count} norma caricata.", other: "{count} norme caricate." },
  "settings.avvio.step.norme.todo": "Nessuna norma caricata.",
  "settings.avvio.step.codice.title": "Codice e vulnerabilità",
  "settings.avvio.step.codice.text":
    "Collega GitHub, Gitea o GitLab: Regia legge rilasci e scansioni, e «Prepara le vulnerabilità» ti dice applicazione per applicazione cosa manca.",
  "settings.avvio.step.codice.done": {
    one: "{count} integrazione con il codice.",
    other: "{count} integrazioni con il codice.",
  },
  "settings.avvio.step.codice.todo": "Nessun repository collegato ancora.",
  "settings.avvio.step.richiesta.title": "Prima richiesta",
  "settings.avvio.step.richiesta.text":
    "Inserisci una richiesta vera per provare il percorso dall'invio alla decisione.",
  "settings.avvio.step.richiesta.done": {
    one: "{count} richiesta inserita.",
    other: "{count} richieste inserite.",
  },
  "settings.avvio.step.richiesta.todo": "Nessuna richiesta ancora.",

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
  "settings.avvio.inArrivo": "In arrivo",
  "settings.avvio.applicato": "Applicato",
  "settings.avvio.anteprima": "Vedi cosa crea",
  "settings.avvio.chiudiAnteprima": "Chiudi l'anteprima",
  "settings.avvio.applica": "Applica il modello",
  "settings.avvio.applicazione": "Applico…",
  "settings.avvio.nonCancellaNiente": "Non cancella né sovrascrive ciò che c'è già.",
  "settings.avvio.tornaAiPassi": "Torna ai passi",
  "settings.avvio.vediApplicato": "Vedi cosa è applicato",
  "settings.avvio.creera": "Applicandolo si creano {new} oggetti; {present} ci sono già e restano come sono.",
  "settings.avvio.fatto": "Fatto: creati {new} oggetti, {present} c'erano già.",
  "settings.avvio.daVerificare": "Da verificare",
  "settings.avvio.usaOrgano": "Usa «{name}», che c'è già dello stesso tipo: non ne crea un secondo.",
  "settings.avvio.notaNormativa":
    "I testi normativi dei cataloghi di partenza sono sintesi scritte da Regia e nessuna persona li ha ancora verificati: non fanno fede. Confrontali con la fonte ufficiale, poi segnali come verificati.",
  "settings.avvio.voci": { one: "{count} voce", other: "{count} voci" },
  "settings.avvio.kind.module": "Moduli accesi",
  "settings.avvio.kind.type": "Tipi di elemento",
  "settings.avvio.kind.process": "Processi",
  "settings.avvio.kind.body": "Organi di governo",
  "settings.avvio.kind.catalog": "Cataloghi normativi",
  // Modello «Demand snello, valutazioni nel progetto» (docs/sviluppo/valutazioni-progetto.md).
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
  "settings.avvio.applicato.nessunModello": "Nessun modello applicato.",
  "settings.avvio.applicato.il": "applicato il {date} da {by}",
  "settings.avvio.applicato.processi": "Processi di partenza",
  "settings.avvio.applicato.cataloghi": "Cataloghi normativi",
  "settings.avvio.applicato.nessunCatalogo": "Nessun catalogo di partenza caricato.",
  "settings.avvio.applicato.organi": "Organi di governo portati dai modelli",
  "settings.avvio.applicato.nessunOrgano": "Nessuno.",
  "settings.avvio.versione": "versione {n}",
  "settings.avvio.processo.original": "Come in partenza",
  "settings.avvio.processo.modified": "Modificato",
  "settings.avvio.processo.unknown": "Non confrontabile",
  "settings.avvio.ripristinatoIl": "ripristinato il {date}",
  "settings.avvio.ripristinaPacchetto": "Ripristina il pacchetto di partenza: {name}",
  "settings.avvio.ripristina": "Ripristina l'originale",
  "settings.avvio.segnaVerificato": "Segna come verificato: {name}",
  "settings.avvio.segnaVerificatoBreve": "Segna come verificato",
  "settings.avvio.verificatoIl": "Verificato il {date} da {by}",
  "settings.avvio.gestisciModuli": "Gestisci i moduli",

  "settings.avvio.cosaCambia": "Cosa cambia",
  "settings.avvio.ripristinoSpiega":
    "«{name}» torna alla versione di partenza e si pubblica come nuova versione (ora è la {version}). La storia resta: potrai sempre tornare indietro.",
  "settings.avvio.nessunaDifferenza": "Nessuna differenza trovata.",
  "settings.avvio.ora": "Ora",
  "settings.avvio.dopo": "Dopo",
  "settings.avvio.bozzaSostituita": "C'è una bozza non pubblicata: verrà sostituita.",
  "settings.avvio.elementiRestano": {
    one: "{count} elemento già avviato resta sulla sua versione; lo sposti dalla pagina Processi.",
    other: "{count} elementi già avviati restano sulla loro versione; li sposti dalla pagina Processi.",
  },
  "settings.avvio.versioneCambiata": "Nel frattempo qualcuno ha pubblicato una nuova versione: riapri l'anteprima.",
  "settings.avvio.ripristino": "Ripristino…",
  "settings.avvio.confermaRipristino": "Conferma il ripristino",
  "settings.avvio.fuoriPercorso": "fuori percorso",
  "settings.avvio.fase": "Fase",
  "settings.avvio.passaggio": "Passaggio",
  "settings.avvio.gate": "Controlli",
  "settings.avvio.regola": "Regola",
  "settings.avvio.stato.dipartenza": "di partenza, da rivedere",
  "settings.avvio.step.starter":
    "Di partenza, da rivedere: c'è già del contenuto, portato da un modello o nato con l'organizzazione, e nessuno l'ha ancora riguardato.",
  "settings.avvio.step.organi.starter": {
    one: "Di partenza, da rivedere: {count} organo, ma dentro non c'è nessuno a parte te.",
    other: "Di partenza, da rivedere: {count} organi, ma dentro non c'è nessuno a parte te.",
  },
  "settings.avvio.vaBeneCosi": "Va bene così",
  "settings.avvio.vaBeneCosiPer": "Va bene così: {name}",
  "settings.avvio.zero.title": "Parti da un modello o da vuoto",
  "settings.avvio.zero.text":
    "Un modello porta in un colpo solo moduli, processi, organi e norme per un tipo di azienda, e poi lo adatti. Se preferisci, parti da vuoto e fai i passi qui sotto uno alla volta.",
  "settings.avvio.zero.fatto": "Hai applicato «{name}»: i passi qui sotto sono quelli da completare.",
  "settings.avvio.zero.scegli": "Scegli un modello",
  "settings.avvio.ora.title": "Ora fai questo",
  "settings.avvio.ora.intro":
    "In quest'ordine: prima le persone nei ruoli e nei team, poi spazi, processi e valutazioni.",
  "settings.avvio.gruppoConteggio": "{new} nuovi · {present} già presenti",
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
  "settings.avvio.applicato.ilSistema": "applicato il {date} dalla riga di comando",
  "settings.avvio.portatoDal": "portato dal modello «{name}»",
} satisfies Source;

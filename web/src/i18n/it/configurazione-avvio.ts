// Primo avvio guidato: «Inizia da qui», modelli per tipo di azienda e cosa è applicato (area «configurazione»).
// Le chiavi iniziano con «configurazione.»: vedi docs/sviluppo/testi-e-lingue.md.
import type { Source } from "../types";

export default {
  "configurazione.avvio.gapsAction": "Assegna i compiti scoperti",
  "configurazione.avvio.gapsTitle": "Persone invitate, compiti da assegnare",
  "configurazione.avvio.path": "configurazione / inizia da qui",
  "configurazione.avvio.title": "Inizia da qui",
  "configurazione.avvio.nav": "Inizia da qui",
  "configurazione.avvio.tab.passi": "Passi",
  "configurazione.avvio.tab.modelli": "Modelli",
  "configurazione.avvio.tab.applicato": "Cosa è applicato",

  "configurazione.avvio.intro":
    "I passi per mettere in piedi l'organizzazione. Lo stato di ogni passo lo calcola il sistema da ciò che c'è davvero: non devi spuntare niente.",
  "configurazione.avvio.progress": "{done} di {total} passi fatti",
  "configurazione.avvio.stato.fatto": "fatto",
  "configurazione.avvio.stato.dafare": "da fare",
  "configurazione.avvio.stato.creato": "Creato",
  "configurazione.avvio.stato.nuovo": "Nuovo",
  "configurazione.avvio.stato.presente": "Già presente",
  "configurazione.avvio.nonServe": "Non serve: il modulo è spento.",
  "configurazione.avvio.apri": "Apri: {name}",
  "configurazione.avvio.rivedi": "Rivedi",
  "configurazione.avvio.vai": "Vai",
  "configurazione.avvio.vediModelli": "Parti da un modello",
  "configurazione.avvio.richiudi": "Richiudi «Inizia da qui»",
  "configurazione.avvio.richiusa": "«Inizia da qui» è richiusa.",
  "configurazione.avvio.riapri": "Riapri",
  "configurazione.avvio.richiudiDopo": "Potrai richiuderla quando tutti i passi sono fatti.",
  "configurazione.avvio.striscia.testo": "Inizia da qui: {done} di {total} passi fatti.",
  "configurazione.avvio.striscia.apri": "Apri",

  "configurazione.avvio.step.organizzazione.title": "Organizzazione e lingua",
  "configurazione.avvio.step.organizzazione.text":
    "Scegli la lingua dell'organizzazione: i nomi di tipi, fasi e processi nascono in quella lingua.",
  "configurazione.avvio.step.organizzazione.done": "La lingua dell'organizzazione è scelta.",
  "configurazione.avvio.step.organizzazione.todo": "Non l'hai ancora scelta: per ora è l'italiano.",
  "configurazione.avvio.step.moduli.title": "Moduli scelti",
  "configurazione.avvio.step.moduli.text":
    "Tieni accese solo le parti del prodotto che usate: le altre spariscono da menu e ricerche.",
  "configurazione.avvio.step.moduli.done": "I moduli sono stati scelti.",
  "configurazione.avvio.step.moduli.todo": "Per ora sono accesi tutti i moduli.",
  "configurazione.avvio.step.persone.title": "Persone invitate",
  "configurazione.avvio.step.persone.text": "Invita colleghe e colleghi e dai a ciascuno il ruolo giusto.",
  "configurazione.avvio.step.persone.done": {
    one: "{count} persona oltre a te.",
    other: "{count} persone oltre a te.",
  },
  "configurazione.avvio.step.persone.gaps": {
    one: "{count} persona oltre a te, ma {gaps} azioni non hanno ancora nessuno che le faccia: dai il ruolo in «Chi fa cosa».",
    other:
      "{count} persone oltre a te, ma {gaps} azioni non hanno ancora nessuno che le faccia: dai il ruolo in «Chi fa cosa».",
  },
  "configurazione.avvio.step.persone.todo": "Per ora ci sei solo tu.",
  "configurazione.avvio.step.team.title": "Team",
  "configurazione.avvio.step.team.text": "Crea i team che fanno il lavoro: ognuno ha la sua board.",
  "configurazione.avvio.step.team.done": { one: "{count} team.", other: "{count} team." },
  "configurazione.avvio.step.team.todo": "Nessun team: la board non ha dove mostrare il lavoro.",
  "configurazione.avvio.step.processo.title": "Processo della richiesta",
  "configurazione.avvio.step.processo.text":
    "Guarda le fasi con cui una richiesta arriva alla decisione e adattale al vostro modo di lavorare.",
  "configurazione.avvio.step.processo.done": "Il processo è stato adattato o confermato.",
  "configurazione.avvio.step.processo.todo":
    "Stai usando il processo di partenza: controllalo, adattalo o parti da un modello.",
  "configurazione.avvio.step.organi.title": "Organi di governo",
  "configurazione.avvio.step.organi.text": "I comitati che decidono: chi ne fa parte e di cosa rispondono.",
  "configurazione.avvio.step.organi.done": { one: "{count} organo di governo.", other: "{count} organi di governo." },
  "configurazione.avvio.step.organi.todo": "C'è solo il comitato investimenti, con te dentro.",
  "configurazione.avvio.step.norme.title": "Norme applicabili",
  "configurazione.avvio.step.norme.text":
    "Carica i cataloghi normativi che vi riguardano e decidi a quali requisiti siete soggetti.",
  "configurazione.avvio.step.norme.done": { one: "{count} norma caricata.", other: "{count} norme caricate." },
  "configurazione.avvio.step.norme.todo": "Nessuna norma caricata.",
  "configurazione.avvio.step.codice.title": "Codice e vulnerabilità",
  "configurazione.avvio.step.codice.text":
    "Collega GitHub, Gitea o GitLab: Regia legge rilasci e scansioni, e «Prepara le vulnerabilità» ti dice applicazione per applicazione cosa manca.",
  "configurazione.avvio.step.codice.done": {
    one: "{count} integrazione con il codice.",
    other: "{count} integrazioni con il codice.",
  },
  "configurazione.avvio.step.codice.todo": "Nessun repository collegato ancora.",
  "configurazione.avvio.step.richiesta.title": "Prima richiesta",
  "configurazione.avvio.step.richiesta.text":
    "Inserisci una richiesta vera per provare il percorso dall'invio alla decisione.",
  "configurazione.avvio.step.richiesta.done": {
    one: "{count} richiesta inserita.",
    other: "{count} richieste inserite.",
  },
  "configurazione.avvio.step.richiesta.todo": "Nessuna richiesta ancora.",

  "configurazione.avvio.modelli.intro":
    "Un modello porta in un colpo solo ciò che serve a un tipo di azienda: moduli, processi, organi di governo e norme. Prima di applicarlo vedi esattamente cosa crea; non cancella e non sovrascrive niente di ciò che c'è già.",
  "configurazione.avvio.modello.banca_assicurazione.nome": "Banca o assicurazione",
  "configurazione.avvio.modello.banca_assicurazione.testo":
    "DORA, NIS2, comitati e rischi IT. Usa insieme conformità, DevSecOps e architettura.",
  "configurazione.avvio.modello.software_house.nome": "Software house",
  "configurazione.avvio.modello.software_house.testo":
    "Prodotto, rilasci e sicurezza della pipeline. Disponibile prossimamente.",
  "configurazione.avvio.modello.pmi.nome": "PMI",
  "configurazione.avvio.modello.pmi.testo":
    "Poche persone e pochi processi: il minimo per partire. Disponibile prossimamente.",
  "configurazione.avvio.modello.pa.nome": "Pubblica amministrazione",
  "configurazione.avvio.modello.pa.testo": "Norme AgID, procedimenti e trasparenza. Disponibile prossimamente.",
  "configurazione.avvio.modello.consulente.nome": "Consulente o studio",
  "configurazione.avvio.modello.consulente.testo": "Più clienti, ognuno con il suo spazio. Disponibile prossimamente.",
  "configurazione.avvio.inArrivo": "In arrivo",
  "configurazione.avvio.applicato": "Applicato",
  "configurazione.avvio.anteprima": "Vedi cosa crea",
  "configurazione.avvio.chiudiAnteprima": "Chiudi l'anteprima",
  "configurazione.avvio.applica": "Applica il modello",
  "configurazione.avvio.applicazione": "Applico…",
  "configurazione.avvio.nonCancellaNiente": "Non cancella né sovrascrive ciò che c'è già.",
  "configurazione.avvio.tornaAiPassi": "Torna ai passi",
  "configurazione.avvio.vediApplicato": "Vedi cosa è applicato",
  "configurazione.avvio.creera": "Applicandolo si creano {new} oggetti; {present} ci sono già e restano come sono.",
  "configurazione.avvio.fatto": "Fatto: creati {new} oggetti, {present} c'erano già.",
  "configurazione.avvio.daVerificare": "Da verificare",
  "configurazione.avvio.usaOrgano": "Usa «{name}», che c'è già dello stesso tipo: non ne crea un secondo.",
  "configurazione.avvio.notaNormativa":
    "I testi normativi dei cataloghi di partenza sono sintesi scritte da Regia e nessuna persona li ha ancora verificati: non fanno fede. Confrontali con la fonte ufficiale, poi segnali come verificati.",
  "configurazione.avvio.voci": { one: "{count} voce", other: "{count} voci" },
  "configurazione.avvio.kind.module": "Moduli accesi",
  "configurazione.avvio.kind.type": "Tipi di elemento",
  "configurazione.avvio.kind.process": "Processi",
  "configurazione.avvio.kind.body": "Organi di governo",
  "configurazione.avvio.kind.catalog": "Cataloghi normativi",
  // Modello «Demand snello, valutazioni nel progetto» (docs/sviluppo/valutazioni-progetto.md).
  "configurazione.avvio.kind.review_type": "Tipi di valutazione",
  "configurazione.avvio.kind.version": "Nuove versioni dei processi",
  "configurazione.avvio.modello.demand_snello.nome": "Demand snello, valutazioni nel progetto",
  "configurazione.avvio.modello.demand_snello.testo":
    "La richiesta decide cosa fare e il budget con una stima di massima; sicurezza, architettura, privacy e compliance si valutano sul progetto e su ogni applicazione toccata. Pubblica nuove versioni dei processi: le richieste già avviate restano sul loro percorso.",
  "configurazione.avvio.kind.setting": "Impostazioni",
  "configurazione.avvio.kind.plan_template": "Modelli di piano",
  "configurazione.avvio.kind.document_plan": "Piano documentale",
  "configurazione.avvio.kind.space": "Spazi dei documenti",
  "configurazione.avvio.kind.approval_policy": "Chi approva",
  "configurazione.avvio.kind.gate_rule": "Gate di rilascio",
  "configurazione.avvio.kind.waiver_class": "Classi di deroga",
  "configurazione.avvio.kind.change_model": "Modelli di change standard",
  "configurazione.avvio.kind.agenda": "Finestre dell'agenda",
  "configurazione.avvio.modello.sdlc_regolato.nome": "SDLC regolato",
  "configurazione.avvio.modello.sdlc_regolato.testo":
    "Demand annuale, valutazioni sul progetto, piano documentale per dimensione, change e CAB solo quando servono, sicurezza per classe. Contenuti d'esempio: i vostri questionari e il vostro catalogo si importano.",

  "configurazione.avvio.applicato.intro":
    "Tutto ciò che è arrivato da un modello o dal pacchetto di partenza, e in che stato è adesso. Un processo modificato si può riportare all'originale: vedi prima cosa cambia.",
  "configurazione.avvio.applicato.modelli": "Modelli applicati",
  "configurazione.avvio.applicato.nessunModello": "Nessun modello applicato.",
  "configurazione.avvio.applicato.il": "applicato il {date} da {by}",
  "configurazione.avvio.applicato.processi": "Processi di partenza",
  "configurazione.avvio.applicato.cataloghi": "Cataloghi normativi",
  "configurazione.avvio.applicato.nessunCatalogo": "Nessun catalogo di partenza caricato.",
  "configurazione.avvio.applicato.organi": "Organi di governo portati dai modelli",
  "configurazione.avvio.applicato.nessunOrgano": "Nessuno.",
  "configurazione.avvio.versione": "versione {n}",
  "configurazione.avvio.processo.original": "Come in partenza",
  "configurazione.avvio.processo.modified": "Modificato",
  "configurazione.avvio.processo.unknown": "Non confrontabile",
  "configurazione.avvio.ripristinatoIl": "ripristinato il {date}",
  "configurazione.avvio.ripristinaPacchetto": "Ripristina il pacchetto di partenza: {name}",
  "configurazione.avvio.ripristina": "Ripristina l'originale",
  "configurazione.avvio.segnaVerificato": "Segna come verificato: {name}",
  "configurazione.avvio.segnaVerificatoBreve": "Segna come verificato",
  "configurazione.avvio.verificatoIl": "Verificato il {date} da {by}",
  "configurazione.avvio.gestisciModuli": "Gestisci i moduli",

  "configurazione.avvio.cosaCambia": "Cosa cambia",
  "configurazione.avvio.ripristinoSpiega":
    "«{name}» torna alla versione di partenza e si pubblica come nuova versione (ora è la {version}). La storia resta: potrai sempre tornare indietro.",
  "configurazione.avvio.nessunaDifferenza": "Nessuna differenza trovata.",
  "configurazione.avvio.ora": "Ora",
  "configurazione.avvio.dopo": "Dopo",
  "configurazione.avvio.bozzaSostituita": "C'è una bozza non pubblicata: verrà sostituita.",
  "configurazione.avvio.elementiRestano": {
    one: "{count} elemento già avviato resta sulla sua versione; lo sposti dalla pagina Processi.",
    other: "{count} elementi già avviati restano sulla loro versione; li sposti dalla pagina Processi.",
  },
  "configurazione.avvio.versioneCambiata":
    "Nel frattempo qualcuno ha pubblicato una nuova versione: riapri l'anteprima.",
  "configurazione.avvio.ripristino": "Ripristino…",
  "configurazione.avvio.confermaRipristino": "Conferma il ripristino",
  "configurazione.avvio.fuoriPercorso": "fuori percorso",
  "configurazione.avvio.fase": "Fase",
  "configurazione.avvio.passaggio": "Passaggio",
  "configurazione.avvio.gate": "Controlli",
  "configurazione.avvio.regola": "Regola",
  "configurazione.avvio.stato.dipartenza": "di partenza, da rivedere",
  "configurazione.avvio.step.starter":
    "Di partenza, da rivedere: c'è già del contenuto, portato da un modello o nato con l'organizzazione, e nessuno l'ha ancora riguardato.",
  "configurazione.avvio.step.organi.starter": {
    one: "Di partenza, da rivedere: {count} organo, ma dentro non c'è nessuno a parte te.",
    other: "Di partenza, da rivedere: {count} organi, ma dentro non c'è nessuno a parte te.",
  },
  "configurazione.avvio.vaBeneCosi": "Va bene così",
  "configurazione.avvio.vaBeneCosiPer": "Va bene così: {name}",
  "configurazione.avvio.zero.title": "Parti da un modello o da vuoto",
  "configurazione.avvio.zero.text":
    "Un modello porta in un colpo solo moduli, processi, organi e norme per un tipo di azienda, e poi lo adatti. Se preferisci, parti da vuoto e fai i passi qui sotto uno alla volta.",
  "configurazione.avvio.zero.fatto": "Hai applicato «{name}»: i passi qui sotto sono quelli da completare.",
  "configurazione.avvio.zero.scegli": "Scegli un modello",
  "configurazione.avvio.ora.title": "Ora fai questo",
  "configurazione.avvio.ora.intro":
    "In quest'ordine: prima le persone nei ruoli e nei team, poi spazi, processi e valutazioni.",
  "configurazione.avvio.gruppoConteggio": "{new} nuovi · {present} già presenti",
  "configurazione.avvio.riga.cambia": "Nel lavoro",
  "configurazione.avvio.riga.somma": "Con altri modelli",
  "configurazione.avvio.riga.indietro": "Tornare indietro",
  "configurazione.avvio.indietro":
    "Non c'è un pulsante «Annulla»: il modello non cancella né sovrascrive niente, ma ciò che crea resta. Gli oggetti nuovi si archiviano o si modificano a mano; un processo modificato si riporta all'originale da «Cosa è applicato».",
  "configurazione.avvio.modello.banca_assicurazione.cambia":
    "Accende conformità, DevSecOps e architettura, carica DORA e NIS2 (testi da verificare) e crea quattro comitati: rischi ICT, sicurezza delle informazioni, architetture e modifiche (CAB).",
  "configurazione.avvio.modello.banca_assicurazione.somma":
    "Si somma agli altri: ciò che c'è già resta com'è. È il modello delle norme e dei comitati del settore; il processo di sviluppo lo porta «SDLC regolato». Il comitato modifiche (CAB) in comune non si duplica.",
  "configurazione.avvio.modello.demand_snello.cambia":
    "Sposta le valutazioni di sicurezza, architettura, privacy e compliance dalla richiesta al progetto, con nuove versioni dei processi: le richieste già avviate restano sul loro percorso.",
  "configurazione.avvio.modello.demand_snello.somma":
    "È la base di «SDLC regolato», che lo include: non servono tutti e due.",
  "configurazione.avvio.modello.sdlc_regolato.cambia":
    "Porta il processo regolato completo: campi, requisiti, questionari, piano documentale per dimensione, gate di rilascio, deroghe, change e CAB, con contenuti d'esempio da sostituire con i vostri.",
  "configurazione.avvio.modello.sdlc_regolato.somma":
    "Include «Demand snello». «Banca o assicurazione» non lo sostituisce: aggiunge le norme e i comitati del settore, e i due si possono applicare uno dopo l'altro.",
  "configurazione.avvio.modello.persona_sola.cambia":
    "Crea un team, una board kanban e un flusso Da fare, In corso, Fatto; spegne domanda e conformità.",
  "configurazione.avvio.modello.persona_sola.somma":
    "È per chi lavora da solo: spegne moduli che gli altri modelli accendono, non si somma a loro.",
  "configurazione.avvio.conferma.titolo": "Applico «{name}»?",
  "configurazione.avvio.conferma.testo":
    "Si creano {new} oggetti nuovi; {present} ci sono già e restano come sono. Non si annulla con un pulsante: vuoi procedere?",
  "configurazione.avvio.conferma.si": "Sì, applica il modello",
  "configurazione.avvio.applicato.ilSistema": "applicato il {date} dalla riga di comando",
  "configurazione.avvio.portatoDal": "portato dal modello «{name}»",
} satisfies Source;

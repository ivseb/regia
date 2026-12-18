// Azioni pronte (docs/sviluppo/azioni-pronte.md): poche domande, anteprima in frasi, conferma.
import type { Source } from "../types";

export default {
  "configurazione.azioniPronte.path": "configurazione / azioni pronte",
  "configurazione.azioniPronte.passi": "Passi",
  "configurazione.azioniPronte.passo": "{n}. {name}",
  "configurazione.azioniPronte.passo.domande": "Cosa vuoi fare",
  "configurazione.azioniPronte.passo.conferma": "Conferma",
  "configurazione.azioniPronte.torna": "Indietro",
  "configurazione.azioniPronte.avanti": "Avanti",
  "configurazione.azioniPronte.conferma": "Conferma e applica",
  "configurazione.azioniPronte.proponi": "Conferma e proponi",
  "configurazione.azioniPronte.anteprima.titolo": "Ecco cosa succederà",
  "configurazione.azioniPronte.anteprima.intro": "Non è stato cambiato niente. Controlla le frasi e conferma.",
  "configurazione.azioniPronte.risultato": "Ecco cosa è successo.",
  "configurazione.azioniPronte.fatto.titolo": "Fatto",
  "configurazione.azioniPronte.fatto.proposta": "Proposta inviata",
  "configurazione.azioniPronte.fatto.altra": "Fai un'altra azione",
  "configurazione.azioniPronte.link.process": "Apri il processo",
  "configurazione.azioniPronte.link.template": "Apri il questionario",
  "configurazione.azioniPronte.link.proposal": "Vedi la modifica proposta",
  "configurazione.azioniPronte.link.vulns": "Apri le scadenze delle vulnerabilità",
  "configurazione.azioniPronte.link.requirement": "Apri la norma",
  "configurazione.azioniPronte.pronte": "Azioni pronte:",
  "configurazione.azioniPronte.vai.domanda": "Aggiungi o togli una domanda",
  "configurazione.azioniPronte.vai.campo": "Rendi obbligatorio un campo",
  "configurazione.azioniPronte.vai.indietro": "Aggiungi un passaggio per tornare indietro",
  "configurazione.azioniPronte.vai.sla": "Cambia i giorni di scadenza",
  "configurazione.azioniPronte.vai.norma": "Vale anche per un'altra applicazione",

  "configurazione.azioniPronte.processo": "Quale processo",
  "configurazione.azioniPronte.nessunProcesso": "Non gestisci nessun processo pubblicato.",
  "configurazione.azioniPronte.bozzaAperta":
    "Questo processo ha una bozza non pubblicata: prima pubblicala o scartala.",

  "configurazione.azioniPronte.domanda.title": "Aggiungi o togli una domanda",
  "configurazione.azioniPronte.domanda.intro":
    "Scegli il questionario del tuo team e dì cosa vuoi cambiare. Le valutazioni già aperte restano come sono: la domanda nuova compare nelle prossime.",
  "configurazione.azioniPronte.domanda.questionario": "Quale questionario",
  "configurazione.azioniPronte.domanda.nessuno": "Non hai questionari da modificare.",
  "configurazione.azioniPronte.domanda.bozza":
    "Questo questionario ha una bozza non pubblicata: prima pubblicala o scartala.",
  "configurazione.azioniPronte.domanda.cosa": "Cosa vuoi fare",
  "configurazione.azioniPronte.domanda.aggiungi": "Aggiungere una domanda",
  "configurazione.azioniPronte.domanda.togli": "Togliere una domanda",
  "configurazione.azioniPronte.domanda.testo": "La domanda",
  "configurazione.azioniPronte.domanda.tipo": "Come si risponde",
  "configurazione.azioniPronte.domanda.tipo.yes_no": "Sì o no",
  "configurazione.azioniPronte.domanda.tipo.text": "Scrivendo un testo",
  "configurazione.azioniPronte.domanda.tipo.single": "Scegliendo tra alcune risposte",
  "configurazione.azioniPronte.domanda.scelte": "Le risposte possibili",
  "configurazione.azioniPronte.domanda.scelteAiuto": "Una per riga, almeno due.",
  "configurazione.azioniPronte.domanda.obbligatoria": "Bisogna rispondere",
  "configurazione.azioniPronte.domanda.sezione": "In quale parte del questionario",
  "configurazione.azioniPronte.domanda.ultimaSezione": "In fondo",
  "configurazione.azioniPronte.domanda.quale": "Quale domanda togliere",

  "configurazione.azioniPronte.campo.title": "Rendi obbligatorio un campo",
  "configurazione.azioniPronte.campo.intro":
    "Scegli un processo, una fase e un campo: da quel momento, per portare una richiesta in quella fase il campo deve essere compilato.",
  "configurazione.azioniPronte.campo.fase": "Per entrare in quale fase",
  "configurazione.azioniPronte.campo.faseAiuto": "La richiesta non entra nella fase se il campo è vuoto.",
  "configurazione.azioniPronte.campo.campo": "Quale campo",

  "configurazione.azioniPronte.indietro.title": "Aggiungi un passaggio per tornare indietro",
  "configurazione.azioniPronte.indietro.intro":
    "Aggiungi un pulsante per riportare una richiesta da una fase a una precedente. Le richieste che oggi sono ferme in quella fase passano da sole alla versione nuova del processo, così lo vedono subito.",
  "configurazione.azioniPronte.indietro.da": "Da quale fase si torna indietro",
  "configurazione.azioniPronte.indietro.a": "In quale fase si torna",
  "configurazione.azioniPronte.indietro.chi": "Chi può farlo",
  "configurazione.azioniPronte.indietro.chiunque": "Nessuno scelto: lo fa chiunque possa modificare la richiesta.",
  "configurazione.azioniPronte.indietro.soloRuoli": "Lo fa solo chi ha uno di questi ruoli sulla richiesta.",

  "configurazione.azioniPronte.sla.title": "Cambia i giorni per correggere",
  "configurazione.azioniPronte.sla.intro":
    "Scegli una gravità e quanti giorni ci sono per correggere le vulnerabilità. Le scadenze di quelle già aperte si ricalcolano.",
  "configurazione.azioniPronte.sla.gravita": "Quale gravità",
  "configurazione.azioniPronte.sla.criticita": "Per quali applicazioni",
  "configurazione.azioniPronte.sla.tutte": "Per tutte",
  "configurazione.azioniPronte.sla.giorni": "Giorni per correggere",
  "configurazione.azioniPronte.sla.oggi": "Oggi: {days} giorni.",

  "configurazione.azioniPronte.norma.title": "Questa norma vale anche per un'applicazione",
  "configurazione.azioniPronte.norma.intro":
    "Scegli una norma e un'applicazione: la norma verrà segnata come applicabile a quell'applicazione. Le altre decisioni già prese restano.",
  "configurazione.azioniPronte.norma.norma": "La norma",
  "configurazione.azioniPronte.norma.normativa": "Quale normativa",
  "configurazione.azioniPronte.norma.requisito": "Quale requisito",
  "configurazione.azioniPronte.norma.applicazione": "Per quale applicazione",
} satisfies Source;

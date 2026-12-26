import type { Source } from "../types";

// Dove tocca un lavoro: le applicazioni sulla strada, che cosa va cambiato e i collegamenti che mancano.
export default {
  "discovery.reach": "Dove tocca questo lavoro",
  "discovery.reach.hint":
    "Regia segue i collegamenti scritti in Architettura, guarda il codice di ogni applicazione e dice quali vanno cambiate.",
  "discovery.reach.start": "Guarda dove tocca",
  "discovery.reach.what": "Che cosa cambia",
  "discovery.reach.whatHint": "Una frase basta: per esempio un dato nuovo, chi lo scrive e chi lo deve vedere.",
  "discovery.reach.from": "Da quali applicazioni parte",
  "discovery.reach.fromHint": "Quelle dove il cambiamento nasce, al massimo cinque. Le altre le trova Regia.",
  "discovery.reach.preview": {
    one: "Sulla strada c’è un’applicazione. Il codice si può leggere di {code}.",
    other: "Sulla strada ci sono {count} applicazioni. Il codice si può leggere di {code}.",
  },
  "discovery.reach.noCode":
    "Di queste applicazioni Regia non può leggere il codice. Si abilita in DevSecOps, nella pagina dell’applicazione.",
  "discovery.reach.alone":
    "In Architettura nessuna applicazione risulta collegata a quella di partenza: Regia guarderà solo lei.",
  "discovery.reach.hidden": {
    one: "Sulla strada c’è un’altra applicazione che non puoi vedere.",
    other: "Sulla strada ci sono altre {count} applicazioni che non puoi vedere.",
  },
  "discovery.reach.more": "La strada continua oltre queste: Regia si ferma alle prime venti.",
  "discovery.reach.consent":
    "La frase, i collegamenti e le parti di codice che servono vanno al servizio AI. L’esito, con i nomi dei file, lo vede tutto il gruppo. Ci vogliono alcuni minuti, e intanto si può fare altro.",
  "discovery.reach.go": "Guarda nel codice",
  "discovery.reach.progress": "{seen} di {count} guardate.",
  "discovery.reach.toChange": {
    one: "{count} da cambiare",
    other: "{count} da cambiare",
  },
  "discovery.reach.count": {
    one: "Un’applicazione guardata: {change} da cambiare, {ask} da chiedere.",
    other:
      "{count} applicazioni sulla strada: {change} da cambiare, {ask} da chiedere, {unread} senza codice da leggere.",
  },
  "discovery.reach.map": "Le applicazioni sulla strada",
  "discovery.reach.isStart": "Si parte da qui",
  "discovery.reach.change": "Da cambiare",
  "discovery.reach.same": "Resta com’è",
  "discovery.reach.ask": "Da chiedere",
  "discovery.reach.unread": "Codice non letto",
  "discovery.reach.askTeam": "Va chiesto a {team}.",
  "discovery.reach.why": "Che cosa succede oggi",
  "discovery.reach.whyOf": "Che cosa succede oggi in {name}",
  "discovery.reach.links": "Dove la strada si interrompe",
  "discovery.reach.linksHint":
    "Nel codice queste applicazioni si parlano, ma in Architettura il collegamento non c’è. Finché manca, Regia non segue quella strada.",
  "discovery.reach.link": "{app} e {with}",
  "discovery.reach.linkAdd": "Aggiungi ad Architettura",
  "discovery.reach.linkHow": "Che collegamento è",
  "discovery.reach.linkChoose": "Scegli…",
  "discovery.reach.linkAdded": "Aggiunto ad Architettura",
  "discovery.reach.linkUnknown": "In Architettura non c’è un’applicazione con questo nome.",
  "discovery.reach.linkAsk": "Lo può aggiungere chi cura Architettura.",
  "discovery.reach.linkAgain": "Hai aggiunto un collegamento: rifai la ricerca per seguire anche quella strada.",
  "discovery.reach.incomplete":
    "L’elenco può essere incompleto: in Architettura manca un collegamento, lo trovi più sotto.",
  "discovery.reach.skipped": {
    one: "Un’altra applicazione con il codice non è stata confrontata: un collegamento che manca potrebbe essere lì.",
    other:
      "Altre {count} applicazioni con il codice non sono state confrontate: un collegamento che manca potrebbe essere lì.",
  },
  "discovery.reach.decide": "Da decidere prima di partire",
  "discovery.reach.versions": "Quale versione del codice ho letto",
  "discovery.reach.again": "Rifai la ricerca",
  "discovery.reach.send": {
    one: "Proponi fra gli impatti l’applicazione da cambiare trovata con «{question}»",
    other: "Proponi fra gli impatti le {count} applicazioni da cambiare trovate con «{question}»",
  },
  "discovery.reach.sendHint": "Le conferma o le toglie chi analizza la richiesta.",
} satisfies Source;

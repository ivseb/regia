// Organigramma e chi dà i pareri (pages/organization).
import type { Source } from "../types";

export default {
  "organization.chart.title": "Organigramma",
  "organization.chart.intro":
    "La struttura dell'organizzazione. Tocca un riquadro per vedere le persone, cambiarlo, spostarlo o aggiungere qualcosa sotto.",
  "organization.chart.empty":
    "Non c'è ancora nessun reparto. Aggiungi il primo, di solito la società, oppure importa l'elenco da un file. Se lavori per conto tuo puoi farne a meno.",
  "organization.chart.add": "Aggiungi reparto",
  "organization.chart.create": "Aggiungi",
  "organization.chart.import": "Importa",
  "organization.chart.reorgs": "Prepara una riorganizzazione",
  "organization.chart.hideArchived": "Nascondi gli archiviati",
  "organization.chart.search": "Cerca un reparto o una persona",
  "organization.chart.morePeople": "Qui le prime {count} persone. Scrivi il nome per intero per trovare le altre.",
  "organization.chart.notFound": "Nessun reparto e nessuna persona con questo nome.",
  "organization.chart.todo": "Da completare:",
  "organization.chart.missingLeads": {
    one: "{count} reparto senza responsabile",
    other: "{count} reparti senza responsabile",
  },
  "organization.chart.missingAdvice": { one: "{count} parere da assegnare", other: "{count} pareri da assegnare" },
  "organization.chart.noLead": "Responsabile da assegnare",
  "organization.chart.assignLater": "Da assegnare",
  "organization.chart.gives": "Dà il parere: {names}",
  "organization.chart.givesTitle": "Pareri che dà",
  "organization.chart.showBelow": { one: "Mostra {count} sotto", other: "Mostra {count} sotto" },
  "organization.chart.hideBelow": "Nascondi quelli sotto",
  "organization.chart.loose": "Senza una società sopra",
  "organization.chart.suppliers": { one: "{count} fornitore", other: "{count} fornitori" },
  "organization.chart.under": "Sotto a",
  "organization.chart.moveUnder": "Sposta {name} sotto a",
  "organization.chart.moveWith": {
    one: "Si sposta anche {count} reparto che sta sotto.",
    other: "Si spostano anche i {count} reparti che stanno sotto.",
  },
  "organization.mine.units": { one: "Il mio reparto", other: "I miei reparti" },
  "organization.mine.programs": { one: "Il mio programma", other: "I miei programmi" },
  "organization.mine.below": "Sotto a {name}",
  "organization.mine.wholeChart": "Vedi tutto l'organigramma",
  "organization.mine.none": "Non guidi nessun reparto. Chi guida che cosa si legge nell'organigramma.",
  "organization.advice.title": "Chi dà i pareri",
  "organization.advice.intro":
    "Alcune richieste hanno bisogno di un parere. Per ognuno scegli il reparto che lo dà. Finché è da assegnare la richiesta aspetta e Regia avvisa chi amministra.",
  "organization.advice.who": "Chi dà il parere: {name}",
  "organization.advice.unassigned": "Da assegnare",
  "organization.advice.notNeeded": "Da noi non serve",
  "organization.advice.types": "Riguarda: {names}",
  "organization.advice.waiting": {
    one: "{count} parere già chiesto aspetta qualcuno",
    other: "{count} pareri già chiesti aspettano qualcuno",
  },
} satisfies Source;

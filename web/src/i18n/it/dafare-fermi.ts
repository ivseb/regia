// «Da fare» utile per ogni ruolo (verifica di usabilità P8, P9, L1, L14, L20, L32, C32): finestre di seduta
// quiete, progetti fermi, rilasci, cicli di test del gruppo, lavoro di oggi in cima, sezioni citate dal riquadro dei ruoli.
import type { Source } from "../types";

export default {
  "dafare.fermi.where": "Le trovi qui sotto, in «{section}».",
  "dafare.fermi.quiet": {
    one: "Una finestra di seduta pubblicata, nessuna prenotazione.",
    other: "{count} finestre di seduta pubblicate, nessuna prenotazione.",
  },
  "dafare.fermi.quietLink": "Apri «Organi e sedute»",
  "dafare.fermi.releases": { one: "Un rilascio pianificato.", other: "{count} rilasci pianificati." },
  "dafare.fermi.releasesLate": {
    one: "Uno ha superato la data prevista.",
    other: "{count} hanno superato la data prevista.",
  },
  "dafare.fermi.releasesLink": "Apri i rilasci",
  "dafare.fermi.decide": { one: "Una cosa da decidere nel DevSecOps", other: "{count} cose da decidere nel DevSecOps" },
  "dafare.fermi.decideIn": { one: "in un prodotto.", other: "in {count} prodotti." },
  "dafare.fermi.decideLink": "Apri la vista d'insieme",
  "dafare.fermi.workTitle": "Il tuo lavoro di oggi",
  "dafare.fermi.summaryWork": {
    one: "Hai un elemento di lavoro aperto.",
    other: "Hai {count} elementi di lavoro aperti.",
  },
  "dafare.empty.titleWork": "Hai del lavoro aperto.",
  "dafare.fermi.stalled.title": "I tuoi progetti fermi",
  "dafare.fermi.stalled.hint":
    "Approvazioni aperte sui progetti di cui sei project manager (che cosa si aspetta, da quanto e chi deve decidere) e cancelli pronti che nessuno ha ancora chiesto.",
  "dafare.fermi.stalled.what": "In attesa di approvazione: {stage}",
  "dafare.fermi.stalled.open": "Apri",
  "dafare.fermi.stalled.toAsk":
    "Il cancello «{phase}» si può chiedere e nessuno lo ha ancora chiesto: finché non lo chiedi il progetto non va avanti.",
  "dafare.fermi.stalled.openPlan": "Apri il progetto",
  "dafare.s.kind.test_cycle": "Ciclo di test aperto",
  "dafare.s.cycleGroup": {
    one: "{count} caso da eseguire, assegnato a {who}",
    other: "{count} casi da eseguire, assegnati a {who}",
  },
  "dafare.s.cycleNobody": {
    one: "{count} caso da eseguire, non ancora assegnato",
    other: "{count} casi da eseguire, non ancora assegnati",
  },
  "dafare.s.openCycle": "Apri il ciclo",
} satisfies Source;

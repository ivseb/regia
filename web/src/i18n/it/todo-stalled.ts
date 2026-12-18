// «Da fare» utile per ogni ruolo: finestre di seduta
// quiete, progetti fermi, rilasci, cicli di test del gruppo, lavoro di oggi in cima, sezioni citate dal riquadro dei ruoli.
import type { Source } from "../types";

export default {
  "todo.fermi.where": "Le trovi qui sotto, in «{section}».",
  "todo.fermi.quiet": {
    one: "Una finestra di seduta pubblicata, nessuna prenotazione.",
    other: "{count} finestre di seduta pubblicate, nessuna prenotazione.",
  },
  "todo.fermi.quietLink": "Apri «Organi e sedute»",
  "todo.fermi.releases": { one: "Un rilascio pianificato.", other: "{count} rilasci pianificati." },
  "todo.fermi.releasesLate": {
    one: "Uno ha superato la data prevista.",
    other: "{count} hanno superato la data prevista.",
  },
  "todo.fermi.releasesLink": "Apri i rilasci",
  "todo.fermi.decide": { one: "Una cosa da decidere nel DevSecOps", other: "{count} cose da decidere nel DevSecOps" },
  "todo.fermi.decideIn": { one: "in un prodotto.", other: "in {count} prodotti." },
  "todo.fermi.decideLink": "Apri la vista d'insieme",
  "todo.fermi.workTitle": "Il tuo lavoro di oggi",
  "todo.fermi.summaryWork": {
    one: "Hai un elemento di lavoro aperto.",
    other: "Hai {count} elementi di lavoro aperti.",
  },
  "todo.empty.titleWork": "Hai del lavoro aperto.",
  "todo.fermi.stalled.title": "I tuoi progetti fermi",
  "todo.fermi.stalled.hint":
    "Approvazioni aperte sui progetti di cui sei project manager (che cosa si aspetta, da quanto e chi deve decidere) e cancelli pronti che nessuno ha ancora chiesto.",
  "todo.fermi.stalled.what": "In attesa di approvazione: {stage}",
  "todo.fermi.stalled.open": "Apri",
  "todo.fermi.stalled.toAsk":
    "Il cancello «{phase}» si può chiedere e nessuno lo ha ancora chiesto: finché non lo chiedi il progetto non va avanti.",
  "todo.fermi.stalled.openPlan": "Apri il progetto",
  "todo.s.kind.test_cycle": "Ciclo di test aperto",
  "todo.s.cycleGroup": {
    one: "{count} caso da eseguire, assegnato a {who}",
    other: "{count} casi da eseguire, assegnati a {who}",
  },
  "todo.s.cycleNobody": {
    one: "{count} caso da eseguire, non ancora assegnato",
    other: "{count} casi da eseguire, non ancora assegnati",
  },
  "todo.s.openCycle": "Apri il ciclo",
} satisfies Source;

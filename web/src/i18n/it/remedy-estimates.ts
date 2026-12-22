// Testi dei gruppi di chiavi «remedy.page.», «remedy.estimates.».
import type { Source } from "../types";

export default {
  // Il rimedio di un controllo del ciclo del rischio (internal/engine/core/remedy.go, risk_assessment).
  "remedy.page.riskAssessment": "Apri «Valuta e tratta»",

  // Passaggio fermo per le stime: chi deve stimare, e il sollecito.
  "remedy.estimates.title": "Stime che mancano",
  "remedy.estimates.waitWho": "Stima di {application} attesa dal team {team} ({who})",
  "remedy.estimates.waitTeam": "Stima di {application} attesa dal team {team}",
  "remedy.estimates.noTeam": "Stima di {application}: l'impatto non ha un team, indicalo nell'impatto",
  "remedy.estimates.where": "Il team la dà dall'impatto, che trova nel suo «Da fare».",
  "remedy.estimates.nudge": "Sollecita",
  "remedy.estimates.nudgeAria": "Sollecita la stima di {application} a {who}",
  "remedy.estimates.sent": "Sollecito mandato a {who}.",
  "remedy.estimates.already": "Già sollecitato nelle ultime 24 ore.",
  "remedy.estimates.none": "Le stime sono arrivate: ricarica la pagina.",
} satisfies Source;

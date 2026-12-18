// Testi dei gruppi di chiavi «committees.meetingActions.», «committees.openConditions.».
import type { Source } from "../types";

export default {
  // Seduta: la decisione che non sposta la richiesta, detta prima del clic.
  "committees.meetingActions.nonSposta": "Questa decisione resta agli atti della seduta e non sposta la richiesta.",
  "committees.meetingActions.serve": "Per farla avanzare serve l'approvazione «{stage}», che decide {who}.",
  "committees.meetingActions.serveSenzaNomi":
    "Per farla avanzare serve l'approvazione «{stage}», che ancora non ha approvatori: chiedi a chi configura le approvazioni.",
  "committees.meetingActions.nessunaAperta":
    "Sulla richiesta non c'è un'approvazione aperta: la fa avanzare chi la segue, dalla sua scheda.",
  "committees.meetingActions.apriRichiesta": "Apri {key}",
  "committees.meetingActions.dopo": "La decisione è agli atti: la richiesta resta in «{state}».",
  // Inizio della seduta: chi la inizia è presente, e la data diversa da oggi si dice.
  "committees.meetingActions.presente": "Risulterai presente; gli altri presenti li segni nelle presenze.",
  "committees.meetingActions.fuoriData":
    "La seduta è prevista per {date}, non oggi. Se la inizi adesso risulta svolta oggi.",
  "committees.meetingActions.iniziaComunque": "Inizia lo stesso",

  // Condizioni dell'approvazione aperte (comitati/OpenConditions.tsx, projects/start_conditions.go).
  "committees.openConditions.title": "Condizioni dell'approvazione da soddisfare",
  "committees.openConditions.help": {
    one: "L'approvazione ha una condizione ancora aperta: «Avvia l'esecuzione» chiederà conferma e il perché.",
    other: "L'approvazione ha {count} condizioni ancora aperte: «Avvia l'esecuzione» chiederà conferma e il perché.",
  },
  "committees.openConditions.owner": "responsabile {owner}",
  "committees.openConditions.noOwner": "senza responsabile",
  "committees.openConditions.due": "entro il {due}",
  "committees.openConditions.late": "scaduta il {due}",
  "committees.openConditions.open": "Apri le approvazioni",
} satisfies Source;

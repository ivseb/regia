// Accordatura 2, C: un solo avvio, menu per ruolo, violazioni solo se valutate dal DPO, team in un posto.
import type { Source } from "../types";

export default {
  // Inizia da qui: una sola guida, con i passi dell'ex percorso guidato
  "accordatura2.c.avvio.ingresso":
    "I passi per mettere in piedi l'organizzazione, con cosa manca e cosa non torna. Per organizzazioni nuove e già attive.",
  "accordatura2.c.avvio.step.spazi.title": "Spazi di lavoro",
  "accordatura2.c.avvio.step.spazi.text":
    "I contenitori di richieste, lavoro e documenti. Ogni spazio ha un responsabile.",
  "accordatura2.c.avvio.step.spazi.done": {
    one: "{count} spazio, con il suo responsabile.",
    other: "{count} spazi, ognuno con il suo responsabile.",
  },
  "accordatura2.c.avvio.step.spazi.todo": "Manca uno spazio, oppure qualcuno non ha ancora un responsabile.",
  "accordatura2.c.avvio.step.valutazioni.title": "Valutazioni e approvazioni",
  "accordatura2.c.avvio.step.valutazioni.text":
    "Chi valuta e chi approva, e quando scatta. Le valutazioni si aprono dalle regole dei processi; le approvazioni dai passaggi di fase.",
  "accordatura2.c.avvio.step.valutazioni.done":
    "Valutazioni e approvazioni sono state definite, o portate da un modello.",
  "accordatura2.c.avvio.step.valutazioni.todo":
    "Nessuna valutazione né regola di approvazione: definiscile o applica un modello.",
  // Menu per ruolo
  "accordatura2.c.menu.mostraTutto": "Mostra tutto il menu",
  "accordatura2.c.menu.soloMio": "Mostra solo il mio menu",
  // Privacy: violazioni e incidenti da valutare
  "accordatura2.c.privacy.daValutare": "Da valutare ({n})",
  "accordatura2.c.privacy.daValutareAiuto":
    "Incidenti che toccano un'applicazione con dati personali o un trattamento, che nessuno ha ancora valutato. Non c'è nessun conto alla rovescia finché non decidi che è una violazione.",
  "accordatura2.c.privacy.daValutareLista": "Incidenti da valutare",
  "accordatura2.c.privacy.altri": "Altri incidenti",
  "accordatura2.c.privacy.eViolazione": "È una violazione",
  "accordatura2.c.privacy.nonEViolazione": "Non è una violazione",
  "accordatura2.c.privacy.homeDaValutare": "Incidenti da valutare",
  "accordatura2.c.privacy.valutaOra": "Valuta gli incidenti",
  "accordatura2.c.privacy.incidenteTitolo": "Incidente su dati personali, da valutare",
  "accordatura2.c.privacy.incidenteDaValutare":
    "Il DPO deve ancora decidere se è una violazione di dati personali. Finché non lo decide non c'è nessuna scadenza.",
  "accordatura2.c.privacy.status.to_assess": "Da valutare",
  "accordatura2.c.privacy.status.none": "Non è una violazione",
  "accordatura2.c.privacy.notifToAssess": "<f>Incidente su dati personali</f>: da valutare se è una violazione",
} satisfies Source;

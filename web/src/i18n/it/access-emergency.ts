// Revisione per responsabile, accesso d'emergenza e segni dei ruoli. Chiavi «access.».
import type { Source } from "../types";

export default {
  // Revisione per responsabile: la parte della campagna sugli incarichi dati su unità e oggetti.
  "access.part.unit_assignments": "Incarichi su unità e oggetti",
  "access.partHelp.unit_assignments":
    "Ogni responsabile d'unità conferma o toglie gli incarichi del suo perimetro; l'esito va in conformità.",

  // Accesso d'emergenza.
  "access.emergency.path": "Il mio profilo",
  "access.emergency.title": "Accesso d'emergenza",
  "access.emergency.intro":
    "Per chi gestisce incidenti fuori orario: ti dai da solo un accesso per poche ore su un'unità o su un oggetto, con un motivo. Il responsabile e chi amministra sono avvisati subito e riesaminano l'accesso dopo.",
  "access.emergency.off": "L'accesso d'emergenza non è attivo in questa organizzazione: lo accende chi amministra.",
  "access.emergency.noRole": "Nessuno dei tuoi ruoli dà l'accesso d'emergenza.",
  "access.emergency.menu": "Accesso d'emergenza",
  "access.emergency.request": "Chiedi l'accesso",
  "access.emergency.role": "Con il ruolo",
  "access.emergency.whereLabel": "Dove",
  "access.emergency.where.unit": "Un'unità",
  "access.emergency.where.element": "Un oggetto",
  "access.emergency.unit": "Unità",
  "access.emergency.chooseUnit": "Scegli l'unità",
  "access.emergency.element": "Oggetto",
  "access.emergency.elementPlaceholder": "Chiave, per esempio APP-12",
  "access.emergency.reason": "Perché serve",
  "access.emergency.hours": "Per quanto tempo",
  "access.emergency.hoursOption": { one: "{count} ora", other: "{count} ore" },
  "access.emergency.notice":
    "L'accesso finisce da solo. Il responsabile dell'unità e chi amministra lo vengono a sapere ora e lo riesaminano dopo.",
  "access.emergency.send": "Chiedi l'accesso d'emergenza",
  "access.emergency.active": "I tuoi accessi in corso",
  "access.emergency.until": "{role}, fino a {date}",
  "access.emergency.reviews": "Accessi d'emergenza da riesaminare",
  "access.emergency.reviewsHelp":
    "Chi ha chiesto l'accesso lo ha fatto da sé, per un'urgenza. Chiudi il riesame dicendo se era giustificato e perché.",
  "access.emergency.running": "In corso",
  "access.emergency.period": "{role}, dal {from} al {to}",
  "access.emergency.note": "Nota del riesame",
  "access.emergency.justified": "Giustificato",
  "access.emergency.notJustified": "Non giustificato",
  "access.emergency.setting.title": "Accesso d'emergenza",
  "access.emergency.setting.help":
    "Chi ha un ruolo marcato «può chiedere l'accesso d'emergenza» si dà da solo, in un'urgenza, un accesso su un'unità o su un oggetto per al più {hours} ore, con un motivo. Il responsabile e chi amministra sono avvisati e riesaminano dopo. Non dà poteri di configurazione.",
  "access.emergency.setting.on": "Accesso d'emergenza attivo",
  "access.notif.emergency": "{member} ha chiesto l'accesso d'emergenza su {target} per {hours} ore: va riesaminato",
  "access.notif.emergencyEnded": "{member} ha finito l'accesso d'emergenza su {target}: il riesame è ancora aperto",

  // Segni del ruolo.
  "access.role.emergency": "Può chiedere l'accesso d'emergenza",
  "access.role.emergencyHelp":
    "Solo per ruoli senza permessi d'amministrazione o di configurazione. La persona che lo ha può darselo, per poche ore, dove non lavora di solito.",
  "access.role.external": "Assegnabile a una persona esterna",
  "access.role.expiryRequired": "Scadenza obbligatoria, al più {days} giorni",
  "access.role.until": "Fino al (al più fra {days} giorni)",
} satisfies Source;

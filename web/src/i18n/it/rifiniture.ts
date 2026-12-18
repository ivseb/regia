// Rifiniture dopo la quarta ondata di correzioni di usabilità: motivazione dei cambi di ruolo, avviso ai
// partecipanti delle sedute spostate o annullate, condizioni di approvazione all'avvio del progetto,
// selettore della richiesta nei change recenti, blocchi dei dati nella Prova.
import type { Source } from "../types";

export default {
  // Ruoli con motivazione (PeopleRoles.tsx, stakeholders.go).
  "rifiniture.ruoli.changeTitle": "Perché cambi {role}?",
  "rifiniture.ruoli.removeTitle": "Perché togli {name} dal ruolo {role}?",
  "rifiniture.ruoli.reasonHelp": "La motivazione resta nella storia della scheda.",
  "rifiniture.storia.motivo": "{text}: «{reason}»",

  // Ambiente di prova: blocchi per fase nel confronto (Prova.tsx, prova_diff.go).
  "rifiniture.prova.blocco": "Blocco per fase: {name}",
  "rifiniture.prova.finoA": "modificabile fino a {phase}",
  "rifiniture.prova.maiBloccato": "sempre modificabile",
  "rifiniture.prova.modo.configured": "configurati da chi amministra il processo",
  "rifiniture.prova.modo.proposed": "proposti, da accettare",
  "rifiniture.prova.modo.dismissed": "proposta scartata",
  "rifiniture.prova.modo.default": "quelli del processo di partenza",

  // Configurazione → DevSecOps, change recenti: la richiesta per nome (Devsecops.tsx).
  "rifiniture.change.nessuna": "Nessuna richiesta",

  // Avviso ai partecipanti di una seduta (Notifications.tsx, notify/sedute.go).
  "rifiniture.seduta.notif.label": "Sedute dei comitati",
  "rifiniture.seduta.notif.hint": "Una seduta a cui partecipi è stata spostata, ha un altro luogo o è stata annullata.",
  "rifiniture.seduta.notif.moved":
    "{actor} ha spostato la seduta <b>{title}</b> ({body}) dal {before_date} alle {before_time} al <b>{date} alle {time}</b>",
  "rifiniture.seduta.notif.relocated":
    "{actor} ha cambiato luogo o collegamento della seduta <b>{title}</b> ({body}) del {date} alle {time}",
  "rifiniture.seduta.notif.cancelled":
    "{actor} ha <d>annullato</d> la seduta <b>{title}</b> ({body}) del {date} alle {time}: {reason}",
  "rifiniture.seduta.notif.plain": "Novità sulla seduta <b>{title}</b> ({body}) del {date}",

  // Condizioni dell'approvazione aperte (comitati/CondizioniAperte.tsx, projects/condizioni_avvio.go).
  "rifiniture.condizioni.title": "Condizioni dell'approvazione da soddisfare",
  "rifiniture.condizioni.help": {
    one: "L'approvazione ha una condizione ancora aperta: «Avvia l'esecuzione» chiederà conferma e il perché.",
    other: "L'approvazione ha {count} condizioni ancora aperte: «Avvia l'esecuzione» chiederà conferma e il perché.",
  },
  "rifiniture.condizioni.owner": "responsabile {owner}",
  "rifiniture.condizioni.noOwner": "senza responsabile",
  "rifiniture.condizioni.due": "entro il {due}",
  "rifiniture.condizioni.late": "scaduta il {due}",
  "rifiniture.condizioni.open": "Apri le approvazioni",
} satisfies Source;

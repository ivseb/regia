// Accesso aziendale: la prova dei gruppi e come si separano.
import type { Source } from "../types";

export default {
  "identity.trial.title": "Prova l'accesso aziendale",
  "identity.trial.start": "Prova",
  "identity.trial.again": "Prova di nuovo",
  "identity.trial.help":
    "Entri con il tuo account aziendale e Regia ti mostra quali gruppi riconosce con le impostazioni salvate. Non cambia niente: né la tua sessione né i tuoi gruppi.",
  "identity.trial.who": "Prova con {account}, {when}",
  "identity.trial.recognised": {
    one: "Regia ha riconosciuto {count} gruppo: {names}.",
    other: "Regia ha riconosciuto {count} gruppi: {names}.",
  },
  "identity.trial.status.read": "Il campo «{claim}» c'è, ma è vuoto: questo account non risulta in nessun gruppo.",
  "identity.trial.status.absent": "Il campo «{claim}» non c'è in quello che manda l'accesso aziendale.",
  "identity.trial.status.unreadable": "Il campo «{claim}» c'è, ma Regia non riesce a leggerlo come elenco di gruppi.",
  "identity.trial.others": "I gruppi potrebbero essere in uno di questi campi:",
  "identity.trial.othersGood": "Altri campi con un elenco:",
  "identity.trial.use": "Usa questo",
  "identity.trial.useNamed": "Usa il campo {claim}",
  "identity.trial.toSave": "scelto: ora premi Salva",
  "identity.trial.problem.denied": "L'accesso di prova è stato annullato o rifiutato dall'accesso aziendale.",
  "identity.trial.problem.unavailable": "L'accesso aziendale non risponde: riprova tra qualche minuto.",
  "identity.trial.problem.invalid":
    "L'accesso aziendale ha risposto, ma la risposta non è valida: controlla la configurazione dell'accesso unico.",
  "identity.trial.separator": "Come sono separati i gruppi",
  "identity.trial.separator.list": "Arrivano in un elenco",
  "identity.trial.separator.comma": "In un testo, con la virgola",
  "identity.trial.separator.semicolon": "In un testo, con il punto e virgola",
  "identity.trial.separator.pipe": "In un testo, con la barra verticale",
  "identity.trial.separator.space": "In un testo, con lo spazio",
  "identity.trial.separatorHelp":
    "Quasi sempre arrivano in un elenco. Cambia solo se l'accesso aziendale manda i gruppi in un testo unico.",
  "identity.trial.unreadableSince":
    "Dal {date} i gruppi dell'accesso aziendale arrivano in una forma che Regia non sa leggere. Nessuno ha perso i suoi gruppi, ma i cambiamenti non arrivano più: fai una prova qui sotto e correggi il campo dei gruppi.",
  "identity.trial.notif":
    "I gruppi dell'accesso aziendale non si leggono più: nessuno ha perso i suoi, ma da ora non si aggiornano",
} satisfies Source;

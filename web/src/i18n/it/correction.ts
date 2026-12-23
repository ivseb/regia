// Correzione di un dato bloccato dalla fase: il dialogo del motivo (components/CorrectionDialog.tsx), i comandi
// sulla scheda, la storia e l'avviso (internal/engine/fields/fields_corrections.go).
import type { Source } from "../types";

export default {
  "correction.title": "Correggi un dato bloccato di {key}",
  "correction.stays": "Resta in «{phase}»: non si ripassa dall'approvazione.",
  "correction.becomes": "diventa",
  "correction.reason": "Perché lo correggi",
  "correction.told": "Riceve un avviso: {names}.",
  "correction.toldMore": {
    one: "Ricevono un avviso: {names} e un'altra persona.",
    other: "Ricevono un avviso: {names} e altre {count} persone.",
  },
  "correction.go": "Conferma la correzione",
  "correction.cancel": "Annulla",
  "correction.empty": "vuoto",
  "correction.yes": "sì",
  "correction.no": "no",
  "correction.effect.unit": "Da qui in poi i budget nuovi di questa richiesta attingono da «{to}».",
  "correction.effect.noUnit": "Senza unità richiedente i budget nuovi non hanno uno stanziamento da cui attingere.",
  "correction.effect.linked": "Il budget già collegato a «{names}» non si sposta da solo: lo sposta la Finanza.",
  "correction.effect.linkedHidden": "Il budget già collegato non si sposta da solo: lo sposta la Finanza.",
  "correction.open": "Correggi",
  "correction.openField": "Correggi «{name}»",
  "correction.hint": "Bloccato in questa fase: quando salvi ti chiediamo il motivo, che resta nella storia.",
  "correction.askRoles": "Bloccato: {key} è in «{phase}». Se è sbagliato lo corregge chi è {who}, senza cambiare fase.",
  "correction.askRolesFor": {
    one: "{names}: bloccato in «{phase}». Se è sbagliato lo corregge chi è {who}, senza cambiare fase.",
    other: "{names}: bloccati in «{phase}». Se c'è un errore li corregge chi è {who}, senza cambiare fase.",
  },
  "correction.lockedFor": {
    one: "{names}: bloccato in «{phase}», si modifica fino a «{until}».",
    other: "{names}: bloccati in «{phase}», si modificano fino a «{until}».",
  },
  "correction.history": "ha corretto «{name}», già bloccato: da «{from}» a «{to}». Motivo: «{reason}»",
  "correction.historyAdmin":
    "ha corretto d'ufficio, da amministratore, «{name}», già bloccato: da «{from}» a «{to}». Motivo: «{reason}»",
  "correction.historyChange": "ha cambiato {name}: da «{from}» a «{to}»",
  "correction.historyReason": "Motivo: «{reason}»",
  "correction.data.estimate_min": "la stima minima",
  "correction.data.estimate_max": "la stima massima",
  "correction.data.mandatory": "l'obbligo normativo",
  "correction.data.regulatory_deadline": "la scadenza normativa",
  "correction.data.driver": "la motivazione principale",
  "correction.data.unit": "l'unità richiedente",
  "correction.data.person_days": "le giornate stimate",
  "correction.data.desired_date": "la data desiderata",
  "correction.data.period": "il periodo previsto",
  "correction.data.currency": "la valuta",
  "correction.notif.label": "Correzioni dopo l'approvazione",
  "correction.notif.hint": "Quando qualcuno corregge un dato già bloccato di ciò che hai approvato o che ti riguarda.",
  "correction.notif.line": "{actor} ha corretto un dato già bloccato di {key} — {fields}: «{reason}»",
} satisfies Source;

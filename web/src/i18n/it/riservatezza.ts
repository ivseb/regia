// Riservatezza della singola richiesta (pages/Riservatezza.tsx, docs/riservatezza.md): etichetta
// «Riservata», sezione «Chi la vede» nella scheda, segno negli elenchi, storia.
import type { Source } from "../types";

export default {
  "riservatezza.label": "Riservata",
  "riservatezza.listMark": "Richiesta riservata",
  "riservatezza.headerHint": "Solo chi è nell'elenco la vede. Per gli altri non esiste: né nelle ricerche, né negli elenchi, né negli avvisi.",
  "riservatezza.title": "Riservatezza",
  "riservatezza.intro": "Una richiesta riservata la vedono solo le persone e i gruppi che scegli qui. Vale anche per ciò che nasce dalla richiesta: impatti e lavoro.",
  "riservatezza.always": "La vedono sempre: chi l'ha creata, i suoi stakeholder, l'amministratore e chi controlla gli audit.",
  "riservatezza.toggle": "Rendi riservata questa richiesta",
  "riservatezza.who": "Chi la vede",
  "riservatezza.members": "Persone",
  "riservatezza.groups": "Gruppi",
  "riservatezza.membersPlaceholder": "Aggiungi una persona",
  "riservatezza.groupsPlaceholder": "Aggiungi un gruppo",
  "riservatezza.none": "Nessuno in più: la vedono solo le persone che la vedono sempre.",
  "riservatezza.inherited": "È riservata perché lo è {key}. L'elenco si cambia da lì.",
  "riservatezza.inheritedOpen": "Apri {key}",
  "riservatezza.save": "Salva chi la vede",
  "riservatezza.saving": "Salvataggio…",
  "riservatezza.saved": "Fatto: la richiesta è riservata.",
  "riservatezza.savedList": "Fatto: l'elenco è cambiato.",
  "riservatezza.removed": "Fatto: la richiesta non è più riservata.",
  "riservatezza.remove": "Togli la riservatezza",
  "riservatezza.removeConfirm": "Togliere la riservatezza? Da subito la richiesta torna visibile a tutti quelli che possono leggere le richieste.",
  "riservatezza.keepMe": "Resti nell'elenco anche se non ti scegli: non puoi perdere la vista della tua richiesta.",
  "riservatezza.readOnly": "Solo chi può modificare la richiesta cambia l'elenco.",
  "riservatezza.history.on": "ha reso riservata la richiesta",
  "riservatezza.history.off": "ha tolto la riservatezza",
  "riservatezza.history.list": "ha cambiato chi vede la richiesta riservata",
} satisfies Source;

// Riservatezza della singola richiesta (pages/Confidentiality.tsx, docs/riservatezza.md): etichetta
// «Riservata», sezione «Chi la vede» nella scheda, segno negli elenchi, storia.
import type { Source } from "../types";

export default {
  "riservatezza.label": "Accesso ristretto",
  "riservatezza.listMark": "Richiesta ad accesso ristretto",
  "riservatezza.headerHint":
    "Solo chi è nell'elenco la vede. Per gli altri non esiste: né nelle ricerche, né negli elenchi, né negli avvisi.",
  "riservatezza.title": "Accesso ristretto",
  "riservatezza.intro":
    "Una richiesta ad accesso ristretto la vedono solo le persone e i gruppi che scegli qui. Vale anche per ciò che nasce dalla richiesta: impatti e lavoro. Non dipende dalla «Classificazione» dei dati.",
  "riservatezza.always":
    "La vedono sempre: chi l'ha creata, i suoi stakeholder, l'amministratore e chi controlla gli audit.",
  "riservatezza.toggle": "Limita l'accesso a questa richiesta",
  "riservatezza.who": "Chi la vede",
  "riservatezza.members": "Persone",
  "riservatezza.groups": "Gruppi",
  "riservatezza.membersPlaceholder": "Aggiungi una persona",
  "riservatezza.groupsPlaceholder": "Aggiungi un gruppo",
  "riservatezza.none": "Nessuno in più: la vedono solo le persone che la vedono sempre.",
  "riservatezza.inherited": "Ha l'accesso ristretto perché lo ha {key}. L'elenco si cambia da lì.",
  "riservatezza.inheritedOpen": "Apri {key}",
  "riservatezza.save": "Salva chi la vede",
  "riservatezza.saving": "Salvataggio…",
  "riservatezza.saved": "Fatto: la richiesta ha l'accesso ristretto.",
  "riservatezza.savedList": "Fatto: l'elenco è cambiato.",
  "riservatezza.removed": "Fatto: la richiesta non ha più l'accesso ristretto.",
  "riservatezza.remove": "Togli l'accesso ristretto",
  "riservatezza.removeConfirm":
    "Togliere l'accesso ristretto? Da subito la richiesta torna visibile a tutti quelli che possono leggere le richieste.",
  "riservatezza.removeWho": "Può togliere l'accesso ristretto solo chi l'ha messo, il responsabile o l'amministratore.",
  "riservatezza.keepMe": "Resti nell'elenco anche se non ti scegli: non puoi perdere la vista della tua richiesta.",
  "riservatezza.readOnly": "Solo chi può modificare la richiesta cambia l'elenco.",
  "riservatezza.history.on": "ha limitato l'accesso alla richiesta",
  "riservatezza.history.off": "ha tolto l'accesso ristretto",
  "riservatezza.history.list": "ha cambiato chi vede la richiesta ad accesso ristretto",
} satisfies Source;

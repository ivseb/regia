// Riservatezza della singola richiesta (pages/elements/Confidentiality.tsx, docs/confidentiality.md): etichetta
// «Riservata», sezione «Chi la vede» nella scheda, segno negli elenchi, storia.
import type { Source } from "../types";

export default {
  "confidentiality.label": "Accesso ristretto",
  "confidentiality.listMark": "Richiesta ad accesso ristretto",
  "confidentiality.headerHint":
    "Solo chi è nell'elenco la vede. Per gli altri non esiste: né nelle ricerche, né negli elenchi, né negli avvisi.",
  "confidentiality.title": "Accesso ristretto",
  "confidentiality.intro":
    "Una richiesta ad accesso ristretto la vedono solo le persone e i gruppi che scegli qui. Vale anche per ciò che nasce dalla richiesta: impatti e lavoro. Non dipende dalla «Classificazione» dei dati.",
  "confidentiality.always":
    "La vedono sempre: chi l'ha creata, i suoi stakeholder, l'amministratore e chi controlla gli audit.",
  "confidentiality.toggle": "Limita l'accesso a questa richiesta",
  "confidentiality.who": "Chi la vede",
  "confidentiality.members": "Persone",
  "confidentiality.groups": "Gruppi",
  "confidentiality.membersPlaceholder": "Aggiungi una persona",
  "confidentiality.groupsPlaceholder": "Aggiungi un gruppo",
  "confidentiality.none": "Nessuno in più: la vedono solo le persone che la vedono sempre.",
  "confidentiality.inherited": "Ha l'accesso ristretto perché lo ha {key}. L'elenco si cambia da lì.",
  "confidentiality.inheritedOpen": "Apri {key}",
  "confidentiality.save": "Salva chi la vede",
  "confidentiality.saving": "Salvataggio…",
  "confidentiality.saved": "Fatto: la richiesta ha l'accesso ristretto.",
  "confidentiality.savedList": "Fatto: l'elenco è cambiato.",
  "confidentiality.removed": "Fatto: la richiesta non ha più l'accesso ristretto.",
  "confidentiality.remove": "Togli l'accesso ristretto",
  "confidentiality.removeConfirm":
    "Togliere l'accesso ristretto? Da subito la richiesta torna visibile a tutti quelli che possono leggere le richieste.",
  "confidentiality.removeWho":
    "Può togliere l'accesso ristretto solo chi l'ha messo, il responsabile o l'amministratore.",
  "confidentiality.keepMe": "Resti nell'elenco anche se non ti scegli: non puoi perdere la vista della tua richiesta.",
  "confidentiality.readOnly": "Solo chi può modificare la richiesta cambia l'elenco.",
  "confidentiality.history.on": "ha limitato l'accesso alla richiesta",
  "confidentiality.history.off": "ha tolto l'accesso ristretto",
  "confidentiality.history.list": "ha cambiato chi vede la richiesta ad accesso ristretto",
} satisfies Source;

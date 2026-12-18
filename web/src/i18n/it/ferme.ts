// Approvazioni ferme: l'elenco per chi amministra un iter (internal/engine/approval/stalled.go, pages/ApprovazioniFerme.tsx).
import type { Source } from "../types";

export default {
  "ferme.all": "Tutte",
  "ferme.filters": "Filtra per motivo",
  "ferme.search": "Cerca per pratica, titolo o decisore",
  "ferme.clear": "Rimuovi filtri",
  "ferme.noMatch": "Nessuna approvazione corrisponde ai filtri.",
  "ferme.note": {
    one: "Un'approvazione ferma negli iter che amministri",
    other: "{count} approvazioni ferme negli iter che amministri",
  },
  "ferme.note.hint": { one: "nessuno può deciderla o è scaduta", other: "nessuno può deciderle o sono scadute" },
  "ferme.path": "Approvazioni",
  "ferme.title": "Approvazioni ferme",
  "ferme.intro":
    "Le richieste aperte degli iter che amministri: prima quelle che nessuno può decidere, poi le scadute. Dalla scheda puoi sollecitare, riassegnare il passo o, se amministri l'organizzazione, decidere d'ufficio.",
  "ferme.col.request": "Richiesta",
  "ferme.col.stage": "Fase",
  "ferme.col.waiting": "Chi decide adesso",
  "ferme.col.why": "Stato",
  "ferme.col.since": "In attesa da",
  "ferme.why.nobody": "Nessuno può decidere",
  "ferme.why.overdue": "Scaduta",
  "ferme.why.waiting": "In attesa",
  "ferme.nobody.hint":
    "Chi decideva non è più attivo, il ruolo è vuoto oppure l'unica persona è chi ha chiesto l'approvazione.",
  "ferme.requestedBy": "chiesta da {name}",
  "ferme.due": "scadenza {date}",
  "ferme.noOne": "nessuno",
  "ferme.empty": "Nessuna approvazione aperta negli iter che amministri.",
  "ferme.count": { one: "{count} ferma su {all} aperte", other: "{count} ferme su {all} aperte" },
} satisfies Source;

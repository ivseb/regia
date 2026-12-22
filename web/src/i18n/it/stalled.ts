// Approvazioni ferme: l'elenco per chi amministra un iter (internal/engine/approval/stalled.go, pages/approvals/StalledApprovals.tsx).
import type { Source } from "../types";

export default {
  "stalled.all": "Tutte",
  "stalled.filters": "Filtra per motivo",
  "stalled.search": "Cerca per pratica, titolo o decisore",
  "stalled.clear": "Rimuovi filtri",
  "stalled.noMatch": "Nessuna approvazione corrisponde ai filtri.",
  "stalled.note": {
    one: "Un'approvazione ferma negli iter che amministri",
    other: "{count} approvazioni ferme negli iter che amministri",
  },
  "stalled.note.hint": { one: "nessuno può deciderla o è scaduta", other: "nessuno può deciderle o sono scadute" },
  "stalled.path": "Approvazioni",
  "stalled.title": "Approvazioni ferme",
  "stalled.intro":
    "Le richieste aperte degli iter che amministri: prima quelle che nessuno può decidere, poi le scadute. Dalla scheda puoi sollecitare, riassegnare il passo o, se amministri l'organizzazione, decidere d'ufficio.",
  "stalled.col.request": "Richiesta",
  "stalled.col.stage": "Fase",
  "stalled.col.waiting": "Chi decide adesso",
  "stalled.col.why": "Stato",
  "stalled.col.since": "In attesa da",
  "stalled.why.nobody": "Nessuno può decidere",
  "stalled.why.overdue": "Scaduta",
  "stalled.why.waiting": "In attesa",
  "stalled.nobody.hint":
    "Chi decideva non è più attivo, il ruolo è vuoto oppure l'unica persona è chi ha chiesto l'approvazione.",
  "stalled.requestedBy": "chiesta da {name}",
  "stalled.due": "scadenza {date}",
  "stalled.noOne": "nessuno",
  "stalled.empty": "Nessuna approvazione aperta negli iter che amministri.",
  "stalled.count": { one: "{count} ferma su {all} aperte", other: "{count} ferme su {all} aperte" },
} satisfies Source;

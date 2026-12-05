// «Da fare» dopo l'unione (verifica di usabilità): budget da preparare, richieste ferme con il rimedio,
// conferma dei passaggi importanti, correzioni delle ore.
import type { Source } from "../types";

export default {
  // Budget da preparare (internal/api/dafare_budget.go)
  "dafare.s.kind.budget": "Budget da preparare",
  "dafare.s.askedBy": "Chiesto da {name}",
  "dafare.s.budgetState.nessuno": "Nessun budget",
  "dafare.s.budgetState.bozza": "Budget in bozza",
  "dafare.s.budgetState.rinviato": "Rinviato: da ripresentare",
  "dafare.s.prepareBudget": "Prepara il budget",
  "dafare.s.waitingNow": "In attesa da poco",
  "dafare.s.waitingSince": "In attesa dal {date}",
  // Richiesta ferma: il motivo e il rimedio sono sotto
  "dafare.s.blockedTitle": "Ferma: {label}",

  // Correzione delle ore chiesta da una persona del team (come in /tempo)
  "dafare.time.correction": "{member} chiede una correzione della settimana {week}: «{reason}»",
  "dafare.time.reopen": "Riapri la settimana",
  "dafare.time.keepClosed": "Lascia chiusa",
  "dafare.time.keepReason": "Perché la lasci chiusa (lo legge la persona)",
  "dafare.time.reopenReason": "Motivo della riapertura (facoltativo, lo legge la persona)",
  "dafare.time.reopened": "Settimana di {member} riaperta: può correggere le ore e inviarla di nuovo.",
  "dafare.time.keptClosed": "Settimana di {member} lasciata chiusa.",
} satisfies Source;

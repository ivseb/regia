// «Da fare» dopo l'unione: budget da preparare, richieste ferme con il rimedio,
// conferma dei passaggi importanti, correzioni delle ore.
import type { Source } from "../types";

export default {
  // Budget da preparare (internal/api/todo/todo_budget.go)
  "todo.s.kind.budget": "Budget da preparare",
  "todo.s.askedBy": "Chiesto da {name}",
  "todo.s.budgetState.none": "Nessun budget",
  "todo.s.budgetState.draft": "Budget in bozza",
  "todo.s.budgetState.deferred": "Rinviato: da ripresentare",
  "todo.s.prepareBudget": "Prepara il budget",
  "todo.s.waitingNow": "In attesa da poco",
  "todo.s.waitingSince": "In attesa dal {date}",
  // Richiesta ferma: il motivo e il rimedio sono sotto
  "todo.s.blockedTitle": "Ferma: {label}",

  // Correzione delle ore chiesta da una persona del team (come in /time)
  "todo.time.correction": "{member} chiede una correzione della settimana {week}: «{reason}»",
  "todo.time.reopen": "Riapri la settimana",
  "todo.time.keepClosed": "Lascia chiusa",
  "todo.time.keepReason": "Perché la lasci chiusa (lo legge la persona)",
  "todo.time.reopenReason": "Motivo della riapertura (facoltativo, lo legge la persona)",
  "todo.time.reopened": "Settimana di {member} riaperta: può correggere le ore e inviarla di nuovo.",
  "todo.time.keptClosed": "Settimana di {member} lasciata chiusa.",
} satisfies Source;

// Il rimedio dei controlli bloccanti: Remedy.tsx, ElementSections.tsx, Summary.tsx.
import type { Source } from "../types";

export default {
  "remedy.estimate": "Aggiorna la stima",
  "remedy.roles": "Assegna {role}",
  "remedy.field": "Compila il campo",
  "remedy.tab": "Apri {tab}",
  "remedy.budget": "Apri il budget",
  "remedy.open": "Apri",
  "remedy.project": "Apri il progetto {key}",
  "remedy.tabName.piano": "il piano",
  "remedy.tabName.analisi": "l'analisi",
  "remedy.tabName.valutazioni": "le valutazioni",
  "remedy.tabName.requisiti": "i requisiti",
  "remedy.tabName.dettagli": "i dettagli",
  "remedy.tabName.approvazioni": "le approvazioni",
  "remedy.blockedBy": "Per «{step}»:",
  // Chi non apre la finanza chiede il budget a chi lo prepara (internal/api/todo_budget.go).
  "remedy.askBudget": "Chiedi il budget alla finanza",
  "remedy.askBudget.sent": {
    one: "Chiesto: la finanza ha l'avviso e la voce in «Da fare».",
    other: "Chiesto: {count} persone della finanza hanno l'avviso e la voce in «Da fare».",
  },
  "remedy.askBudget.already": "Il budget è già stato chiesto oggi: la finanza ha la voce in «Da fare».",
  "remedy.askBudget.nobody":
    "Nessuno può preparare il budget: chiedi a chi amministra l'organizzazione di dare a qualcuno il ruolo Finanza.",
} satisfies Source;

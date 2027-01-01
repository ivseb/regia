// Il rimedio dei controlli bloccanti: Remedy.tsx, ElementSections.tsx, Summary.tsx.
import type { Source } from "../types";

export default {
  "remedy.estimate": "Compila i dati",
  "remedy.roles": "Assegna {role}",
  "remedy.field": "Compila il campo",
  "remedy.tab": "Apri {tab}",
  "remedy.budget": "Apri il budget",
  "remedy.open": "Apri",
  "remedy.project": "Apri il progetto {key}",
  "remedy.tabName.plan": "il piano",
  "remedy.tabName.analysis": "l'analisi",
  "remedy.tabName.assessments": "le valutazioni",
  "remedy.tabName.requirements": "i requisiti",
  "remedy.tabName.details": "i dettagli",
  "remedy.tabName.approvals": "le approvazioni",
  "remedy.tabName.wp": "le parti",
  "remedy.blockedBy": "Per «{step}»:",
  // Chi non apre la finanza chiede il budget a chi lo prepara (internal/api/todo/todo_budget.go).
  "remedy.askBudget": "Chiedi il budget alla finanza",
  "remedy.askBudget.sent": {
    one: "Chiesto: la finanza ha l'avviso e la voce in «Da fare».",
    other: "Chiesto: {count} persone della finanza hanno l'avviso e la voce in «Da fare».",
  },
  "remedy.askBudget.already": "Il budget è già stato chiesto oggi: la finanza ha la voce in «Da fare».",
  "remedy.askBudget.nobody":
    "Nessuno può preparare il budget: chiedi a chi amministra l'organizzazione di dare a qualcuno il ruolo Finanza.",
} satisfies Source;

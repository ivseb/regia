// Il rimedio dei controlli bloccanti (verifica di usabilità, G4): Rimedio.tsx, ElementSections.tsx, Scheda.tsx.
import type { Source } from "../types";

export default {
  "rimedio.estimate": "Aggiorna la stima",
  "rimedio.roles": "Assegna {role}",
  "rimedio.field": "Compila il campo",
  "rimedio.tab": "Apri {tab}",
  "rimedio.budget": "Apri il budget",
  "rimedio.open": "Apri",
  "rimedio.project": "Apri il progetto {key}",
  "rimedio.tabName.piano": "il piano",
  "rimedio.tabName.analisi": "l'analisi",
  "rimedio.tabName.valutazioni": "le valutazioni",
  "rimedio.tabName.requisiti": "i requisiti",
  "rimedio.tabName.dettagli": "i dettagli",
  "rimedio.tabName.approvazioni": "le approvazioni",
  "rimedio.blockedBy": "Per «{step}»:",
  // Chi non apre la finanza chiede il budget a chi lo prepara (internal/api/dafare_budget.go).
  "rimedio.askBudget": "Chiedi il budget alla finanza",
  "rimedio.askBudget.sent": {
    one: "Chiesto: la finanza ha l'avviso e la voce in «Da fare».",
    other: "Chiesto: {count} persone della finanza hanno l'avviso e la voce in «Da fare».",
  },
  "rimedio.askBudget.already": "Il budget è già stato chiesto oggi: la finanza ha la voce in «Da fare».",
  "rimedio.askBudget.nobody":
    "Nessuno può preparare il budget: chiedi a chi amministra l'organizzazione di dare a qualcuno il ruolo Finanza.",
} satisfies Source;

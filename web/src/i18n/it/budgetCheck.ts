// Il budget nella Sintesi e il controllo «serve il budget approvato» (verifica di usabilità, N2 e G5).
import type { Source } from "../types";

export default {
  "budgetCheck.warning": "Budget non approvato.",
  "budgetCheck.warningState.nessuno":
    "La richiesta non ha ancora un budget: preparalo in Finanza e mandalo in approvazione.",
  "budgetCheck.warningState.bozza": "La proposta di budget è ancora in bozza: completala e mandala in approvazione.",
  "budgetCheck.warningState.inviato":
    "La proposta di budget aspetta la decisione: la richiesta si approva dopo il budget.",
  "budgetCheck.project":
    "Il progetto e le richieste da cui nasce non hanno un budget approvato: l'avvio dell'esecuzione chiede conferma.",
  "budgetCheck.state.nessuno": "nessuno",
  "budgetCheck.state.bozza": "in bozza",
  "budgetCheck.state.inviato": "in approvazione",
  "budgetCheck.state.approvato": "approvato",
  "budgetCheck.num.estimate": "Stima {amount}",
  "budgetCheck.num.approved": "approvato {amount}",
  "budgetCheck.num.budget": "budget {amount} ({state})",
  "budgetCheck.num.noBudget": "nessun budget",
  "budgetCheck.title": "Controllo del budget nel processo",
  "budgetCheck.offerOff":
    "Il processo «{process}» non controlla il budget prima di {steps}: una richiesta si può approvare senza budget approvato. Vuoi attivare il controllo?",
  "budgetCheck.offerOn":
    "Il processo «{process}» controlla il budget prima di {steps}. Puoi cambiare il controllo o toglierlo.",
  "budgetCheck.mode.strict": "Serve il budget approvato",
  "budgetCheck.mode.soft":
    "Basta che il budget non sia in sospeso: una richiesta senza budget passa, una con il budget in bozza o in approvazione aspetta",
  "budgetCheck.mode.off": "Nessun controllo sul budget",
  "budgetCheck.save": "Applica al processo",
  "budgetCheck.saveHint":
    "Nasce una nuova versione del processo; le richieste ferme prima dell'approvazione passano alla versione nuova.",
  "budgetCheck.saved": "Fatto: il processo ha una nuova versione.",
  "budgetCheck.draft": "Il processo ha una bozza aperta: pubblicala o scartala, poi cambia il controllo.",
  "budgetCheck.confirmTitle": "Prima di «{step}»",
  "budgetCheck.confirmGo": "Procedi comunque",
  "budgetCheck.confirmBack": "Annulla",
} satisfies Source;

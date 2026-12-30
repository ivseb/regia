// Il budget nella Sintesi e il controllo «serve il budget approvato».
import type { Source } from "../types";

export default {
  "budgetCheck.warning": "Budget non approvato.",
  "budgetCheck.warningState.none":
    "La richiesta non ha ancora un budget: scrivilo in «Budget e costi» e mandalo in approvazione.",
  "budgetCheck.warningState.draft": "La proposta di budget è ancora in bozza: completala e mandala in approvazione.",
  "budgetCheck.warningState.submitted":
    "La proposta di budget aspetta la decisione: la richiesta si approva dopo il budget.",
  "budgetCheck.project.running": "Il lavoro è partito senza un budget approvato.",
  "budgetCheck.project.draft": "La proposta è ancora in bozza: va completata e mandata in approvazione.",
  "budgetCheck.project.submitted": "La proposta aspetta la decisione di chi approva i budget.",
  "budgetCheck.project.byFinance": "Lo prepara chi segue la finanza.",
  "budgetCheck.project.byRequest":
    "Si scrive nella richiesta {requests}, in «Budget e costi»: lo prepara chi segue la richiesta o la finanza.",
  "budgetCheck.project.byHiddenRequest":
    "Si scrive nella richiesta da cui nasce il progetto: lo prepara chi segue la richiesta o la finanza.",
  "budgetCheck.state.none": "nessuno",
  "budgetCheck.state.draft": "in bozza",
  "budgetCheck.state.submitted": "in approvazione",
  "budgetCheck.state.approved": "approvato",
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

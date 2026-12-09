// Errori del tipo e del progetto del ciclo, dei criteri di uscita e dell'accettazione (internal/modules/testmgmt).
import type { Source } from "../types";

export default {
  "errors.validation.testing.cycle_kind": "Il tipo di ciclo non è tra quelli previsti: sistema, integrazione, accettazione, regressione, prestazioni, sicurezza.",
  "errors.validation.testing.project_type": "L'elemento indicato non è un progetto.",
  "errors.validation.testing.exit_criteria": "I criteri di uscita non sono validi: i numeri vanno da 0 a 100000 e la percentuale da 0 a 100.",
  "errors.validation.testing.exit_not_met": "Non si può chiedere l'accettazione: {lines}",
  "errors.validation.testing.acceptance_locked": "L'accettazione è già stata chiesta o firmata: il tipo e il progetto del ciclo non si cambiano.",
  "errors.validation.testing.acceptance_project": "Per chiedere l'accettazione il ciclo deve appartenere a un progetto.",
  "errors.validation.testing.acceptance_kind": "L'accettazione si chiede solo per i cicli di tipo accettazione.",
  "errors.validation.testing.acceptance_signed": "Il ciclo è già firmato.",
  "errors.validation.testing.acceptance_empty": "Il ciclo non ha nessun caso pianificato.",
  "errors.validation.testing.acceptance_off": "Le approvazioni non sono attive in questa organizzazione.",
  "errors.validation.testing.acceptance_no_approvers": "Nel progetto non c'è nessun referente di business che possa firmare: indicalo tra i ruoli del progetto.",
} satisfies Source;

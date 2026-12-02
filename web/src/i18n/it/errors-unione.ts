// Errori della «Chiedi il budget alla finanza» (internal/api/dafare_budget.go).
import type { Source } from "../types";

export default {
  "errors.validation.budget.ask_approved": "Il budget è già approvato: non serve chiederlo alla finanza.",
} satisfies Source;

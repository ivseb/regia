// Una catena sola per budget e richiesta (G13): l'impostazione nelle regole del budget. Chiavi «budget.catena.».
import type { Source } from "../types";

export default {
  "budget.catena.label": "Budget e richiesta si approvano",
  "budget.catena.together": "Insieme",
  "budget.catena.separate": "Separatamente",
  "budget.catena.help":
    "Insieme: chi ha già approvato il budget non approva di nuovo la richiesta; chi non l'ha approvato (per esempio il comitato) decide comunque. Separatamente: due approvazioni distinte.",
} satisfies Source;

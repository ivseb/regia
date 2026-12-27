// Tetti del budget: budget in approvazione sullo stesso nodo e stato dell'ultimo esito. Chiavi «budget.tetti.».
import type { Source } from "../types";

export default {
  "budget.tetti.pending": "In approvazione da altri",
  "budget.tetti.pendingExceeds":
    "Altri budget aspettano una firma sugli stessi soldi: se passano prima loro, a questo mancano {amount}.",
  "budget.tetti.outcome.rejected": "respinto",
  "budget.tetti.outcome.deferred": "rinviato",
  "budget.tetti.outcome.withdrawn": "ritirato",
} satisfies Source;

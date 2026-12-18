// Importo approvato diverso dal presentato (G9) e «in approvazione» nell'albero. Chiavi «budget.importo.».
import type { Source } from "../types";

export default {
  "budget.importo.label": "Importo approvato (facoltativo)",
  "budget.importo.help":
    "Se approvi meno di quanto è stato presentato, scrivi qui il totale: le voci si riducono in proporzione e chi ha preparato il budget lo viene a sapere. Vuoto = si approva l'importo presentato.",
  "budget.importo.save": "Imposta l'importo",
  "budget.importo.clear": "Approva l'importo presentato",
  "budget.importo.set":
    "Si approverà {approved} invece di {presented}. L'importo si applica con la tua decisione di approvazione.",
  "budget.importo.same": "Si approverà l'importo presentato: {presented}.",
  "budget.importo.tooHigh": "L'importo approvato non può superare quello presentato ({presented}).",
  "budget.importo.invalid": "Scrivi un importo valido.",
  "budget.importo.reduced": "Presentato {presented}, approvato {approved}",
  "budget.importo.pendingNote": "in approvazione: {amount}",
} satisfies Source;
